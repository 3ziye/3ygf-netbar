// Package boot implements the PXE/iPXE network boot chain of disklessd:
// ProxyDHCP (UDP 67), TFTP firmware delivery (UDP 69), an HTTP iPXE boot
// script endpoint and static firmware serving. The script chainloads iPXE and
// boots the machine from the server-side iSCSI target via "sanboot iscsi:...".
package boot

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config configures the PXE/iPXE boot services.
type Config struct {
	ProxyDHCPAddr   string // UDP listen addr for ProxyDHCP (default ":67"; empty disables)
	TFTPAddr        string // UDP listen addr for TFTP (default ":69"; empty disables)
	BootDir         string // firmware directory (default "data/boot")
	BIOSFile        string // BIOS PXE filename (default "undionly.kpxe")
	EFIFile         string // x64 UEFI PXE filename (default "ipxe.efi")
	HTTPBase        string // HTTP base URL advertised to iPXE (empty: auto from server IP + HTTPPort)
	HTTPPort        string // disklessd HTTP port when HTTPBase is empty (default "22005")
	ServerIP        string // advertised server IPv4 (empty: inferred)
	IQN             string // iSCSI target IQN written into boot script
	IscsiPort       int    // iSCSI TCP port for boot script (default 3260)
	InitiatorPrefix string // iSCSI initiator IQN prefix (default "iqn.2024-01.netbar:")
	CHAPUser        string
	CHAPSecret      string
	MachinePrefix   string // machine ID prefix when no mapping exists (default "PXE-")
	Logf            func(format string, args ...any)
}

// Server provides the PXE/iPXE boot chain.
type Server struct {
	cfg      Config
	serverIP string
	httpBase string
	ip4      net.IP
	logf     func(format string, args ...any)
}

// New builds a boot server and resolves the advertised IP/HTTP base.
func New(cfg Config) *Server {
	if cfg.BootDir == "" {
		cfg.BootDir = "data/boot"
	}
	if cfg.BIOSFile == "" {
		cfg.BIOSFile = "undionly.kpxe"
	}
	if cfg.EFIFile == "" {
		cfg.EFIFile = "ipxe.efi"
	}
	if cfg.HTTPPort == "" {
		cfg.HTTPPort = "22005"
	}
	if cfg.IQN == "" {
		cfg.IQN = "iqn.2024-01.netbar:diskless"
	}
	if cfg.InitiatorPrefix == "" {
		cfg.InitiatorPrefix = "iqn.2024-01.netbar:"
	}
	if cfg.IscsiPort == 0 {
		cfg.IscsiPort = 3260
	}
	if cfg.MachinePrefix == "" {
		cfg.MachinePrefix = "PXE-"
	}
	logf := cfg.Logf
	if logf == nil {
		logf = log.Printf
	}
	s := &Server{cfg: cfg, logf: logf}
	s.serverIP = strings.TrimSpace(cfg.ServerIP)
	if s.serverIP == "" {
		if cfg.HTTPBase != "" {
			if u, err := url.Parse(cfg.HTTPBase); err == nil && u.Hostname() != "" {
				s.serverIP = u.Hostname()
			}
		}
	}
	if s.serverIP == "" || net.ParseIP(s.serverIP) == nil {
		if ip := firstNonLoopbackIPv4(); ip != "" && s.serverIP == "" {
			s.serverIP = ip
		}
	}
	if s.serverIP == "" {
		s.serverIP = "127.0.0.1"
	}
	if ip := net.ParseIP(s.serverIP).To4(); ip != nil {
		s.ip4 = ip
	} else {
		s.ip4 = net.IPv4(127, 0, 0, 1)
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.HTTPBase), "/")
	if base == "" {
		base = "http://" + net.JoinHostPort(s.serverIP, cfg.HTTPPort)
	}
	s.httpBase = base
	return s
}

// ServerIP returns the advertised IPv4 address.
func (s *Server) ServerIP() string { return s.serverIP }

// HTTPBase returns the advertised HTTP base URL used in boot scripts.
func (s *Server) HTTPBase() string { return s.httpBase }

func (s *Server) log(format string, args ...any) {
	if s.logf != nil {
		s.logf(format, args...)
	}
}

func firstNonLoopbackIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

// Start launches ProxyDHCP and TFTP listeners in the background. Bind errors
// are logged and do not stop the HTTP server, so disklessd stays usable even
// without privileged ports or firmware files.
func (s *Server) Start(ctx context.Context) {
	var wg sync.WaitGroup
	if strings.TrimSpace(s.cfg.ProxyDHCPAddr) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.serveProxyDHCP(ctx)
		}()
	}
	if strings.TrimSpace(s.cfg.TFTPAddr) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.serveTFTP(ctx)
		}()
	}
	_ = wg
}

// Register mounts the HTTP boot endpoints (/boot/script and /boot/{file}).
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /boot/script", s.handleBootScript)
	mux.HandleFunc("GET /boot/{file}", s.handleBootFile)
}

func (s *Server) handleBootScript(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mac := strings.TrimSpace(q.Get("mac"))
	explicitID := strings.TrimSpace(q.Get("machine_id"))
	uuid := strings.TrimSpace(q.Get("uuid"))
	machineID := s.resolveMachineID(mac, explicitID, uuid)
	if machineID == "" {
		http.Error(w, "无法确定机位", http.StatusBadRequest)
		return
	}
	script := s.buildBootScript(machineID)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(script))
}

func (s *Server) buildBootScript(machineID string) string {
	var b strings.Builder
	b.WriteString("#!ipxe\n")
	b.WriteString("echo NETBAR diskless boot machine=" + safeLine(machineID) + "\n")
	b.WriteString(":retry\n")
	b.WriteString("dhcp || goto retry\n")
	b.WriteString("set initiator-iqn " + safeLine(s.cfg.InitiatorPrefix+machineID) + "\n")
	if s.cfg.CHAPUser != "" {
		b.WriteString("set username " + safeLine(s.cfg.CHAPUser) + "\n")
	}
	if s.cfg.CHAPSecret != "" {
		b.WriteString("set password " + safeLine(s.cfg.CHAPSecret) + "\n")
	}
	port := ""
	if s.cfg.IscsiPort != 0 && s.cfg.IscsiPort != 3260 {
		port = strconv.Itoa(s.cfg.IscsiPort)
	}
	uri := fmt.Sprintf("iscsi:%s::%s:0:%s", s.serverIP, port, s.cfg.IQN)
	b.WriteString("sanboot --no-describe " + safeLine(uri) + " || goto retry\n")
	return b.String()
}

func safeLine(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}

func (s *Server) resolveMachineID(mac, explicitID, uuid string) string {
	if explicitID != "" {
		return sanitizeMachineID(explicitID)
	}
	normMAC := normalizeMAC(mac)
	if normMAC != "" {
		if mapped := s.lookupMachineMap(normMAC); mapped != "" {
			return mapped
		}
	}
	suffix := normMAC
	if suffix == "" && uuid != "" {
		suffix = sanitizeMachineID(strings.ToUpper(uuid))
	}
	if suffix == "" {
		return sanitizeMachineID(s.cfg.MachinePrefix + "UNKNOWN")
	}
	return sanitizeMachineID(s.cfg.MachinePrefix + suffix)
}

func normalizeMAC(mac string) string {
	repl := strings.NewReplacer(":", "", "-", "", ".", "", " ", "")
	out := strings.ToUpper(repl.Replace(strings.TrimSpace(mac)))
	for _, r := range out {
		if (r < '0' || r > '9') && (r < 'A' || r > 'F') {
			return ""
		}
	}
	if len(out) != 12 {
		return ""
	}
	return out
}

func sanitizeMachineID(id string) string {
	id = strings.TrimSpace(id)
	var b strings.Builder
	for _, r := range id {
		switch {
		case (r >= 'a' && r <= 'z'), (r >= 'A' && r <= 'Z'), (r >= '0' && r <= '9'), r == '-', r == '_', r == '.', r == '@':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

// lookupMachineMap reads <BootDir>/machines.json mapping MAC addresses
// ("aa:bb:cc:dd:ee:ff" or "AABBCCDDEEFF") to machine IDs.
func (s *Server) lookupMachineMap(normMAC string) string {
	path := filepath.Join(s.cfg.BootDir, "machines.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var raw map[string]string
	if err := json.Unmarshal(b, &raw); err != nil {
		s.log("解析机位映射 %s 失败: %v", path, err)
		return ""
	}
	for k, v := range raw {
		if normalizeMAC(k) == normMAC {
			if id := sanitizeMachineID(v); id != "" {
				return id
			}
		}
	}
	return ""
}

func (s *Server) handleBootFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	data, ok, err := s.firmware(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		msg := fmt.Sprintf("固件 %s 不存在：请将 iPXE 固件放入 %s（BIOS: %s，x64 UEFI: %s）", name, s.cfg.BootDir, s.cfg.BIOSFile, s.cfg.EFIFile)
		http.Error(w, html.EscapeString(msg), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// firmware returns the bytes of a whitelisted firmware file from BootDir.
func (s *Server) firmware(name string) ([]byte, bool, error) {
	name = strings.TrimLeft(strings.TrimSpace(name), "/")
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return nil, false, nil
	}
	if name != s.cfg.BIOSFile && name != s.cfg.EFIFile {
		return nil, false, nil
	}
	path := filepath.Join(s.cfg.BootDir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// udpAddrFromString resolves a listen address such as ":67" or "127.0.0.1:0".
func udpAddrFromString(addr string) (*net.UDPAddr, error) {
	if addr == "" {
		return nil, fmt.Errorf("空监听地址")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		// Accept ":67" and "67".
		portStr = strings.TrimPrefix(addr, ":")
		host = ""
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("端口非法: %s", addr)
	}
	ip := net.ParseIP(host)
	if host != "" && ip == nil {
		return nil, fmt.Errorf("地址非法: %s", addr)
	}
	return &net.UDPAddr{IP: ip, Port: port}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
