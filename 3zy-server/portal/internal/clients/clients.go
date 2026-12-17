// Package clients implements portal's connections to IDC and the various backend programs.
// 3zy-server uses the standard library HTTP/JSON throughout; every endpoint can be tested with curl.
package clients

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Each program listens on a local port by default; override with the NETBAR_<module>_URL environment variable.
var defaults = map[string]string{
	"billingd":   "http://127.0.0.1:9101",
	"shopd":      "http://127.0.0.1:9102",
	"clientmgrd": "http://127.0.0.1:9103",
	"gamed":      "http://127.0.0.1:9104",
	"disklessd":  "http://127.0.0.1:9105",
	"opsd":       "http://127.0.0.1:9106",
	"auditd":     "http://127.0.0.1:9107",
}

var probePaths = map[string]string{
	"billingd":   "/health",
	"shopd":      "/api/products",
	"clientmgrd": "/api/machines",
	"gamed":      "/api/games",
	"disklessd":  "/health",
	"opsd":       "/api/status",
	"auditd":     "/api/status",
	"idc":        "/api/manifest",
}

// EndpointStatus is the observable state of a single connection.
type EndpointStatus struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Path      string `json:"path"`
	Direction string `json:"direction"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
	LastCheck string `json:"last_check"`
	LastOK    string `json:"last_ok"`
	Requests  int64  `json:"requests"`
	Failures  int64  `json:"failures"`
}

// Summary aggregates connection counts and request volumes.
type Summary struct {
	Total    int   `json:"total"`
	Online   int   `json:"online"`
	Offline  int   `json:"offline"`
	Requests int64 `json:"requests"`
	Failures int64 `json:"failures"`
}

// ConnectionReport is used by /api/connections and the /status page.
type ConnectionReport struct {
	GeneratedAt string           `json:"generated_at"`
	Center      string           `json:"center"`
	Summary     Summary          `json:"summary"`
	Endpoints   []EndpointStatus `json:"endpoints"`
}

// Hub holds all endpoint addresses, a short-timeout client, and cumulative stats.
type Hub struct {
	base   map[string]string
	client *http.Client
	mu     sync.Mutex
	stats  map[string]*EndpointStatus
}

// New creates the connection hub, applies environment-variable overrides, and includes IDC in unified probing.
func New(idcURL string) *Hub {
	base := make(map[string]string, len(defaults)+1)
	for name, url := range defaults {
		key := "NETBAR_" + name + "_URL"
		if v := os.Getenv(key); v != "" {
			url = v
		}
		base[name] = url
	}
	base["idc"] = strings.TrimRight(idcURL, "/")
	h := &Hub{
		base:   base,
		client: &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}},
		stats:  map[string]*EndpointStatus{},
	}
	for name, u := range base {
		h.stats[name] = &EndpointStatus{
			Name: name, URL: u, Path: probePaths[name],
			Direction: "outbound", Status: "unknown",
		}
	}
	// disklessd is a C++ program that calls portald inbound; here we only perform a health probe.
	h.stats["disklessd"].Direction = "inbound+probe"
	return h
}

// Call invokes a module's HTTP GET endpoint and decodes the result into out; nothing is decoded if out is nil.
func (h *Hub) Call(module, path string, out any) error {
	base, ok := h.base[module]
	if !ok {
		return fmt.Errorf("未知模块 %s", module)
	}
	start := time.Now()
	err := h.get(base+path, out)
	h.record(module, path, time.Since(start), err)
	return err
}

// Post invokes a module's HTTP POST endpoint and records connection status uniformly.
func (h *Hub) Post(module, path string, body io.Reader, out any) error {
	base, ok := h.base[module]
	if !ok {
		return fmt.Errorf("未知模块 %s", module)
	}
	start := time.Now()
	req, err := http.NewRequest(http.MethodPost, base+path, body)
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		var resp *http.Response
		resp, err = h.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				err = fmt.Errorf("HTTP %d", resp.StatusCode)
			} else if out != nil {
				err = json.NewDecoder(resp.Body).Decode(out)
			}
		}
	}
	h.record(module, path, time.Since(start), err)
	return err
}

func (h *Hub) get(target string, out any) error {
	resp, err := h.client.Get(target)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (h *Hub) record(module, path string, latency time.Duration, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.stats[module]
	if !ok {
		return
	}
	now := time.Now().Format(time.RFC3339)
	s.Path = path
	s.LastCheck = now
	s.Requests++
	s.LatencyMS = latency.Milliseconds()
	if err != nil {
		s.Status = "offline"
		s.Failures++
		s.Error = err.Error()
		return
	}
	s.Status = "online"
	s.LastOK = now
	s.Error = ""
}

// Probe concurrently checks all connections and returns a report with a summary (for live status-page refresh).
func (h *Hub) Probe() ConnectionReport {
	var wg sync.WaitGroup
	h.mu.Lock()
	names := make([]string, 0, len(h.stats))
	for name := range h.stats {
		names = append(names, name)
	}
	h.mu.Unlock()
	sort.Strings(names)
	for _, name := range names {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			h.mu.Lock()
			path := h.stats[name].Path
			h.mu.Unlock()
			_ = h.Call(name, path, nil)
		}(name)
	}
	wg.Wait()
	return h.Report()
}

// Report returns a snapshot of the current connection status without issuing new requests.
func (h *Hub) Report() ConnectionReport {
	h.mu.Lock()
	defer h.mu.Unlock()
	report := ConnectionReport{
		GeneratedAt: time.Now().Format(time.RFC3339),
		Center:      "portald",
		Endpoints:   make([]EndpointStatus, 0, len(h.stats)),
	}
	for _, name := range []string{"idc", "billingd", "shopd", "clientmgrd", "gamed", "disklessd", "opsd", "auditd"} {
		s, ok := h.stats[name]
		if !ok {
			continue
		}
		copy := *s
		report.Endpoints = append(report.Endpoints, copy)
		report.Summary.Total++
		if copy.Status == "online" {
			report.Summary.Online++
		} else {
			report.Summary.Offline++
		}
		report.Summary.Requests += copy.Requests
		report.Summary.Failures += copy.Failures
	}
	return report
}

// Snapshot is an aggregated snapshot of each module's data for one bootstrap.
type Snapshot struct {
	Billing      map[string]any    `json:"billing"`
	Products     []map[string]any  `json:"products"`
	Machines     []map[string]any  `json:"machines"`
	GameVersions []map[string]any  `json:"game_versions"`
	Ops          map[string]any    `json:"ops"`
	Audit        map[string]any    `json:"audit"`
	Status       map[string]string `json:"status"`
}

// Snapshot aggregates module data concurrently; one failing module does not affect the rest (marked offline).
func (h *Hub) Snapshot() Snapshot {
	s := Snapshot{
		Billing: map[string]any{}, Products: []map[string]any{},
		Machines: []map[string]any{}, GameVersions: []map[string]any{},
		Ops: map[string]any{}, Audit: map[string]any{}, Status: map[string]string{},
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	fail := func(name string) {
		mu.Lock()
		s.Status[name] = "offline"
		mu.Unlock()
	}
	ok := func(name string) {
		mu.Lock()
		s.Status[name] = "online"
		mu.Unlock()
	}

	tasks := []struct {
		name string
		path string
		out  any
	}{
		{"billingd", "/api/sessions", &s.Billing},
		{"shopd", "/api/products", &s.Products},
		{"clientmgrd", "/api/machines", &s.Machines},
		{"gamed", "/api/games", &s.GameVersions},
		{"opsd", "/api/status", &s.Ops},
		{"auditd", "/api/status", &s.Audit},
	}
	for _, t := range tasks {
		wg.Add(1)
		go func(name, path string, out any) {
			defer wg.Done()
			if err := h.Call(name, path, out); err != nil {
				fail(name)
				return
			}
			ok(name)
		}(t.name, t.path, t.out)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := h.Call("disklessd", "/health", nil); err != nil {
			fail("disklessd")
			return
		}
		ok("disklessd")
	}()
	wg.Wait()
	return s
}
