// Package idcreport handles server login/registration with IDC and periodic reporting of the client list and status.
// It uses HTTP/JSON; after login it reports with X-Server-Token; failures degrade gracefully without blocking the main flow.
package idcreport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpclient"
	"netbar-idc/protocol"
)

// Reporter holds the server identity and IDC token.
type Reporter struct {
	mu        sync.RWMutex
	idcURL    string
	serverID  string
	name      string
	version   string
	secret    string
	clientmgr string // clientmgr address
	token     string
	client    *http.Client
	// channelClient must outlast IDC's 25s long-poll; the 3s client times out on every empty poll.
	channelClient *http.Client
	loggedIn      bool
	lastSync  time.Time
	lastErr   string
	license   *protocol.LicenseCheckResult // latest license check result
	// Ops heartbeat status (shown on /health).
	lastHeartbeat    time.Time
	lastHeartbeatErr string
	// Channel client state.
	channelURL string
	dispatcher ChannelDispatcher
	seenIDs    map[string]time.Time // inbound message dedup
}

// New creates the reporter. An empty serverID disables reporting (Reporter.Enabled=false).
func New(idcURL, serverID, name, version, secret, clientmgr string) *Reporter {
	return &Reporter{
		idcURL:    trimSlash(idcURL),
		serverID:  serverID,
		name:      name,
		version:   version,
		secret:    secret,
		clientmgr:     trimSlash(clientmgr),
		client:        httpclient.NoProxy(3 * time.Second),
		channelClient: httpclient.NoProxy(35 * time.Second),
	}
}

func (r *Reporter) Enabled() bool { return r.serverID != "" }

// Status returns the reporter's status (shown on /health).
func (r *Reporter) Status() map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	last := ""
	if !r.lastSync.IsZero() {
		last = r.lastSync.Format(time.RFC3339)
	}
	return map[string]any{
		"enabled": r.Enabled(), "server_id": r.serverID, "logged_in": r.loggedIn,
		"last_sync": last, "last_error": r.lastErr,
		"license":        r.license,
		"last_heartbeat": heartbeatStr(r.lastHeartbeat),
		"heartbeat_err":  r.lastHeartbeatErr,
	}
}

func heartbeatStr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// Login registers with IDC and obtains a token; on failure it records the error and returns.
func (r *Reporter) Login() error {
	if !r.Enabled() {
		return nil
	}
	// HMAC login: sign "login\n<server_id>\n<ts>\n<nonce>" with SHA256(secret).
	// The raw secret never leaves the store; IDC stores only SHA256(secret).
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := fmt.Sprintf("%016x", rand.Uint64())
	key := authkit.Hash(r.secret)
	msg := "login\n" + r.serverID + "\n" + ts + "\n" + nonce
	sig := authkit.Sign(key, msg)
	payload := map[string]any{
		"server_id": r.serverID, "name": r.name, "version": r.version,
		"ts": ts, "nonce": nonce, "sig": sig,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, r.idcURL+"/api/server/login", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		r.setErr(err.Error())
		return err
	}
	defer resp.Body.Close()
	var out struct {
		OK         bool   `json:"ok"`
		Token      string `json:"token"`
		ServerID   string `json:"server_id"`
		ExpiresAt  string `json:"expires_at"`
		ChannelURL string `json:"channel_url"`
		HeartbeatS int    `json:"heartbeat_s"`
		Error      string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		r.setErr(err.Error())
		return err
	}
	if resp.StatusCode != http.StatusOK || !out.OK || out.Token == "" {
		err := fmt.Errorf("IDC 服务端登录失败 HTTP %d: %s", resp.StatusCode, out.Error)
		r.setErr(err.Error())
		return err
	}
	r.mu.Lock()
	r.token = out.Token
	r.channelURL = out.ChannelURL
	r.loggedIn = true
	r.lastErr = ""
	if r.seenIDs == nil {
		r.seenIDs = map[string]time.Time{}
	}
	r.mu.Unlock()
	log.Printf("[idcreport] 已登录 IDC(HMAC)，server_id=%s token=%s...", r.serverID, out.Token[:8])
	return nil
}

// SyncOnce pulls the machine list from clientmgr and reports it to IDC.
// If the login has expired, it logs in again once automatically.
func (r *Reporter) SyncOnce() error {
	if !r.Enabled() {
		return nil
	}
	r.mu.RLock()
	token := r.token
	r.mu.RUnlock()
	if token == "" {
		if err := r.Login(); err != nil {
			return err
		}
		r.mu.RLock()
		token = r.token
		r.mu.RUnlock()
	}

	machines, err := r.fetchMachines()
	if err != nil {
		r.setErr(err.Error())
		return err
	}

	report := protocol.ServerReport{
		ServerID: r.serverID, Version: r.version, Machines: machines,
		ReportedAt: time.Now().UTC().Format(time.RFC3339),
	}
	body, _ := json.Marshal(report)
	req, err := http.NewRequest(http.MethodPost, r.idcURL+"/api/server/machines", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Server-Token", token)
	resp, err := r.client.Do(req)
	if err != nil {
		r.setErr(err.Error())
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		// Token expired: log in again and retry once.
		_ = resp.Body.Close()
		if err := r.Login(); err != nil {
			return err
		}
		r.mu.RLock()
		token = r.token
		r.mu.RUnlock()
		req2, _ := http.NewRequest(http.MethodPost, r.idcURL+"/api/server/machines", bytes.NewReader(body))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Server-Token", token)
		resp2, err := r.client.Do(req2)
		if err != nil {
			r.setErr(err.Error())
			return err
		}
		defer resp2.Body.Close()
		resp = resp2
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("IDC 上报客户机失败 HTTP %d", resp.StatusCode)
		r.setErr(err.Error())
		return err
	}
	r.mu.Lock()
	r.lastSync = time.Now()
	r.lastErr = ""
	r.mu.Unlock()
	return nil
}

// fetchMachines reads the machine list from clientmgr and converts it to IDC protocol structs.
func (r *Reporter) fetchMachines() ([]protocol.MachineState, error) {
	resp, err := r.client.Get(r.clientmgr + "/api/machines")
	if err != nil {
		return nil, fmt.Errorf("clientmgr不可用: %v", err)
	}
	defer resp.Body.Close()
	var raw []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("解析客户机列表失败: %v", err)
	}
	out := make([]protocol.MachineState, 0, len(raw))
	for _, m := range raw {
		id, _ := m["id"].(string)
		if id == "" {
			continue
		}
		ip, _ := m["ip"].(string)
		status, _ := m["status"].(string)
		hb, _ := m["last_heartbeat"].(string)
		version, _ := m["version"].(string)
		out = append(out, protocol.MachineState{
			MachineID: id, IP: ip, Version: version, Status: status, LastSeen: hb,
		})
	}
	return out, nil
}

// PatchConfig fetches the patch config manifest from IDC and passes it through to client patchers.
// Clients do not connect to IDC directly and are proxied here; when IDC is unreachable it returns an error for the caller to degrade.
func (r *Reporter) PatchConfig() ([]byte, error) {
	resp, err := r.client.Get(r.idcURL + "/api/patches/config")
	if err != nil {
		return nil, fmt.Errorf("IDC 补丁配置不可用: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IDC 补丁配置 HTTP %d", resp.StatusCode)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Run is a long-lived loop that reports every interval after a successful login. The caller starts it in a goroutine.
func (r *Reporter) Run(interval time.Duration) {
	if !r.Enabled() {
		return
	}
	if err := r.Login(); err != nil {
		log.Printf("[idcreport] 首次登录 IDC 失败（将重试）: %v", err)
	}
	// Report once right after startup so IDC sees the machine list without waiting a full interval.
	if err := r.SyncOnce(); err != nil {
		log.Printf("[idcreport] 上报客户机失败: %v", err)
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		if err := r.SyncOnce(); err != nil {
			log.Printf("[idcreport] 上报客户机失败: %v", err)
		}
	}
}

func (r *Reporter) setErr(msg string) {
	r.mu.Lock()
	r.lastErr = msg
	r.mu.Unlock()
}

func trimSlash(s string) string {
	for len(s) > 1 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// ===== License / daily stats / remote ops integration (built-in IDC modules) ======

// postJSON performs a POST with X-Server-Token; an expired token triggers one re-login and retry.
func (r *Reporter) postJSON(path string, body any) error {
	if err := r.ensureToken(); err != nil {
		return err
	}
	do := func(tok string) (*http.Response, error) {
		data, _ := json.Marshal(body)
		req, err := http.NewRequest(http.MethodPost, r.idcURL+path, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Server-Token", tok)
		return r.client.Do(req)
	}
	r.mu.RLock()
	tok := r.token
	r.mu.RUnlock()
	resp, err := do(tok)
	if err != nil {
		r.setErr(err.Error())
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		if err := r.Login(); err != nil {
			return err
		}
		r.mu.RLock()
		tok = r.token
		r.mu.RUnlock()
		resp, err = do(tok)
		if err != nil {
			r.setErr(err.Error())
			return err
		}
		defer resp.Body.Close()
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("IDC %s 返回 HTTP %d", path, resp.StatusCode)
		r.setErr(err.Error())
		return err
	}
	r.setErr("")
	return nil
}

// ensureToken makes sure an IDC token is held.
func (r *Reporter) ensureToken() error {
	r.mu.RLock()
	tok := r.token
	r.mu.RUnlock()
	if tok != "" {
		return nil
	}
	return r.Login()
}

// CheckLicense validates the license with IDC (on server start/renewal) and caches the result in Reporter.
func (r *Reporter) CheckLicense() (*protocol.LicenseCheckResult, error) {
	if !r.Enabled() {
		return nil, nil
	}
	if err := r.ensureToken(); err != nil {
		return nil, err
	}
	do := func(tok string) (*http.Response, error) {
		data, _ := json.Marshal(map[string]string{"server_id": r.serverID})
		req, err := http.NewRequest(http.MethodPost, r.idcURL+"/api/server/license/check", bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Server-Token", tok)
		return r.client.Do(req)
	}
	r.mu.RLock()
	tok := r.token
	r.mu.RUnlock()
	resp, err := do(tok)
	if err != nil {
		r.setErr(err.Error())
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		if err := r.Login(); err != nil {
			return nil, err
		}
		r.mu.RLock()
		tok = r.token
		r.mu.RUnlock()
		resp, err = do(tok)
		if err != nil {
			r.setErr(err.Error())
			return nil, err
		}
		defer resp.Body.Close()
	}
	var out protocol.LicenseCheckResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		r.setErr(err.Error())
		return nil, err
	}
	r.mu.Lock()
	r.license = &out
	r.mu.Unlock()
	r.setErr("")
	return &out, nil
}

// License returns the latest license check result (may be nil if disabled or never checked).
func (r *Reporter) License() *protocol.LicenseCheckResult {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.license
}

// SendOpsHeartbeat reports one ops heartbeat (component health + machine metrics).
func (r *Reporter) SendOpsHeartbeat(h protocol.OpsHeartbeat) error {
	if !r.Enabled() {
		return nil
	}
	h.ServerID = r.serverID
	if err := r.postJSON("/api/server/heartbeat", h); err != nil {
		r.mu.Lock()
		r.lastHeartbeatErr = err.Error()
		r.mu.Unlock()
		return err
	}
	r.mu.Lock()
	r.lastHeartbeatErr = ""
	r.lastHeartbeat = time.Now()
	r.mu.Unlock()
	return nil
}

// SendDailyStats reports a day's operational data (idempotent: overwrites the same day).
func (r *Reporter) SendDailyStats(s protocol.StoreDailyStats) error {
	if !r.Enabled() {
		return nil
	}
	s.ServerID = r.serverID
	return r.postJSON("/api/server/stats", s)
}

// SendUpdates reports the installed special-resource package versions per target end (client/server/cashier).
func (r *Reporter) SendUpdates(targets map[string]protocol.TargetUpdate) error {
	if !r.Enabled() {
		return nil
	}
	return r.postJSON("/api/server/updates", protocol.ServerUpdates{ServerID: r.serverID, Targets: targets})
}

// RunOps is the ops loop: the caller supplies getHeartbeat (portald assembles component health and metrics).
// It sends a heartbeat every hbInterval and checks the license every 30 minutes. The caller starts it in a goroutine.
func (r *Reporter) RunOps(hbInterval time.Duration, getHeartbeat func() *protocol.OpsHeartbeat) {
	if !r.Enabled() || getHeartbeat == nil {
		return
	}
	// Check the license once at startup.
	if res, err := r.CheckLicense(); err != nil {
		log.Printf("[idcreport] 授权校验失败（将重试）: %v", err)
	} else if res != nil && !res.Allowed {
		log.Printf("[idcreport] 授权校验未通过: %s", res.Reason)
	} else if res != nil {
		log.Printf("[idcreport] 授权有效：机位 %d，模块 %v，有效期至 %s", res.Seats, res.Modules, res.ValidUntil)
	}
	hb := time.NewTicker(hbInterval)
	defer hb.Stop()
	lic := time.NewTicker(30 * time.Minute)
	defer lic.Stop()
	for {
		select {
		case <-hb.C:
			if h := getHeartbeat(); h != nil {
				if err := r.SendOpsHeartbeat(*h); err != nil {
					log.Printf("[idcreport] 运维心跳上报失败: %v", err)
				}
			}
		case <-lic.C:
			if res, err := r.CheckLicense(); err == nil && res != nil && !res.Allowed {
				log.Printf("[idcreport] 授权校验未通过: %s", res.Reason)
			}
		}
	}
}

// RunStats is the daily-stats loop: the caller supplies collectDailyStats (aggregating billing/shop).
// It reports the day's data every interval (idempotent overwrite). The caller starts it in a goroutine.
func (r *Reporter) RunStats(interval time.Duration, collect func() *protocol.StoreDailyStats) {
	if !r.Enabled() || collect == nil {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		if s := collect(); s != nil {
			if err := r.SendDailyStats(*s); err != nil {
				log.Printf("[idcreport] 运营日报上报失败: %v", err)
			}
		}
	}
}
