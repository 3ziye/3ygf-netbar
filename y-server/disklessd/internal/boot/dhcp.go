package boot

import (
	"context"
	"encoding/binary"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const dhcpMagic = 0x63825363

type dhcpReq struct {
	xid         [4]byte
	flags       uint16
	ciaddr      net.IP
	giaddr      net.IP
	chaddr      []byte
	msgType     byte
	arch        uint16
	vendorClass string
	userClass   string
	uuid        []byte
}

func (r *dhcpReq) macString() string {
	if len(r.chaddr) == 0 {
		return ""
	}
	return net.HardwareAddr(r.chaddr).String()
}

func (r *dhcpReq) uuidString() string {
	if len(r.uuid) == 0 {
		return ""
	}
	s := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(string(r.uuid)), "\x00"))
	if strings.HasPrefix(s, "0X") {
		s = s[2:]
	}
	return s
}

// parseDHCP extracts a PXE/iPXE DHCP request from a BOOTP packet.
func parseDHCP(b []byte) (*dhcpReq, bool) {
	if len(b) < 240 || b[0] != 1 || b[1] != 1 {
		return nil, false
	}
	if binary.BigEndian.Uint32(b[236:240]) != dhcpMagic {
		return nil, false
	}
	hlen := int(b[2])
	if hlen <= 0 || hlen > 16 {
		hlen = 6
	}
	r := &dhcpReq{}
	copy(r.xid[:], b[4:8])
	r.flags = binary.BigEndian.Uint16(b[10:12])
	r.ciaddr = net.IPv4(b[12], b[13], b[14], b[15])
	r.giaddr = net.IPv4(b[24], b[25], b[26], b[27])
	r.chaddr = append([]byte(nil), b[28:28+hlen]...)
	for i := 240; i < len(b); {
		code := b[i]
		i++
		if code == 0 {
			continue
		}
		if code == 255 {
			break
		}
		if i >= len(b) {
			break
		}
		l := int(b[i])
		i++
		if i+l > len(b) {
			break
		}
		val := b[i : i+l]
		i += l
		switch code {
		case 53:
			if l >= 1 {
				r.msgType = val[0]
			}
		case 60:
			r.vendorClass = string(val)
		case 77:
			r.userClass = string(val)
		case 93:
			if l >= 2 {
				r.arch = binary.BigEndian.Uint16(val[:2])
			}
		case 97:
			r.uuid = append([]byte(nil), val...)
		}
	}
	if r.msgType == 0 {
		return nil, false
	}
	return r, true
}

func (r *dhcpReq) isIPXE() bool {
	if strings.Contains(strings.ToLower(r.userClass), "ipxe") {
		return true
	}
	return strings.Contains(strings.ToLower(r.vendorClass), "ipxe")
}

func (r *dhcpReq) isPXE() bool {
	if r.isIPXE() {
		return true
	}
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(r.vendorClass)), "PXECLIENT")
}

func (r *dhcpReq) isUEFI() bool {
	return r.arch == 6 || r.arch == 7 || r.arch == 9
}

// bootFile decides the DHCP bootfile: PXE ROMs get the iPXE firmware over
// TFTP, while already-running iPXE gets an HTTP boot script URL.
func (s *Server) bootFile(r *dhcpReq) (name string, isScript bool) {
	if r.isIPXE() {
		q := url.Values{}
		mac := strings.ToLower(r.macString())
		if mac != "" {
			q.Set("mac", mac)
		}
		if u := r.uuidString(); u != "" {
			q.Set("uuid", u)
		}
		if r.arch != 0 {
			q.Set("arch", strconv.Itoa(int(r.arch)))
		}
		return s.httpBase + "/boot/script?" + q.Encode(), true
	}
	if r.isUEFI() {
		return s.cfg.EFIFile, false
	}
	return s.cfg.BIOSFile, false
}

// buildDHCPReply builds a ProxyDHCP Offer (for Discover) or Ack (for Request).
func (s *Server) buildDHCPReply(req *dhcpReq) []byte {
	if req.msgType != 1 && req.msgType != 3 {
		return nil
	}
	if !req.isPXE() {
		return nil
	}
	bootfile, isScript := s.bootFile(req)
	b := make([]byte, 240)
	b[0] = 2 // BOOTREPLY
	b[1] = 1
	b[2] = 6
	b[3] = 0
	copy(b[4:8], req.xid[:])
	flags := req.flags
	if req.giaddr == nil || req.giaddr.Equal(net.IPv4zero) {
		flags |= 0x8000 // broadcast reply so a 0.0.0.0 client receives it
	}
	binary.BigEndian.PutUint16(b[10:12], flags)
	// ciaddr/yiaddr stay 0: ProxyDHCP does not assign an IP address.
	copy(b[20:24], s.ip4)
	if req.giaddr != nil {
		copy(b[24:28], req.giaddr.To4())
	}
	copy(b[28:44], req.chaddr)
	if !isScript && len(bootfile) < 128 {
		copy(b[108:236], bootfile)
	}
	binary.BigEndian.PutUint32(b[236:240], dhcpMagic)

	var opts []byte
	addOpt := func(code byte, val []byte) {
		if len(val) > 255 {
			val = val[:255]
		}
		opts = append(opts, code, byte(len(val)))
		opts = append(opts, val...)
	}
	msgType := byte(2) // DHCPOFFER
	if req.msgType == 3 {
		msgType = 5 // DHCPACK
	}
	addOpt(53, []byte{msgType})
	addOpt(54, s.ip4)
	addOpt(60, []byte("PXEClient"))
	addOpt(66, []byte(s.serverIP))
	addOpt(67, []byte(bootfile))
	if len(req.uuid) > 0 {
		addOpt(97, req.uuid)
	}
	// PXE vendor options: PXE_DISCOVERY_CONTROL (6) = 8 tells the ROM to use
	// the boot filename provided in this offer without boot-server discovery.
	addOpt(43, []byte{6, 1, 8})
	opts = append(opts, 255)
	b = append(b, opts...)
	for len(b) < 300 {
		b = append(b, 0)
	}
	return b
}

func (s *Server) dhcpDestination(req *dhcpReq, from *net.UDPAddr) *net.UDPAddr {
	if req.giaddr != nil && !req.giaddr.Equal(net.IPv4zero) {
		return &net.UDPAddr{IP: req.giaddr, Port: 67}
	}
	if req.ciaddr != nil && !req.ciaddr.Equal(net.IPv4zero) {
		return &net.UDPAddr{IP: req.ciaddr, Port: 68}
	}
	if from != nil && from.IP != nil && from.IP.IsLoopback() {
		return &net.UDPAddr{IP: from.IP, Port: from.Port}
	}
	return &net.UDPAddr{IP: net.IPv4bcast, Port: 68}
}

// handleDHCPPacket is the pure packet-processing path used by the UDP server
// and unit tests. It returns the reply packet and destination (nil when the
// packet should be ignored).
func (s *Server) handleDHCPPacket(pkt []byte, from *net.UDPAddr) ([]byte, *net.UDPAddr) {
	req, ok := parseDHCP(pkt)
	if !ok || !req.isPXE() {
		return nil, nil
	}
	reply := s.buildDHCPReply(req)
	if reply == nil {
		return nil, nil
	}
	return reply, s.dhcpDestination(req, from)
}

func (s *Server) serveProxyDHCP(ctx context.Context) {
	addr, err := udpAddrFromString(s.cfg.ProxyDHCPAddr)
	if err != nil {
		s.log("ProxyDHCP 地址非法（跳过）: %v", err)
		return
	}
	pc, err := net.ListenUDP("udp4", addr)
	if err != nil {
		s.log("ProxyDHCP 监听 %s 失败（跳过，HTTP/iSCSI 仍可用）: %v", s.cfg.ProxyDHCPAddr, err)
		return
	}
	defer pc.Close()
	if err := setBroadcast(pc); err != nil {
		s.log("ProxyDHCP 设置广播选项失败（可能无法回复 0.0.0.0 客户端）: %v", err)
	}
	s.log("[disklessd] ProxyDHCP 监听 %s（server=%s boot-http=%s bios=%s efi=%s）",
		s.cfg.ProxyDHCPAddr, s.serverIP, s.httpBase, s.cfg.BIOSFile, s.cfg.EFIFile)
	stop := context.AfterFunc(ctx, func() { _ = pc.Close() })
	defer stop()
	buf := make([]byte, 4096)
	for {
		n, from, err := pc.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		pkt := append([]byte(nil), buf[:n]...)
		reply, dst := s.handleDHCPPacket(pkt, from)
		if reply == nil || dst == nil {
			continue
		}
		if _, err := pc.WriteToUDP(reply, dst); err != nil {
			s.log("ProxyDHCP 回复 %s 失败: %v", dst, err)
		}
	}
}
