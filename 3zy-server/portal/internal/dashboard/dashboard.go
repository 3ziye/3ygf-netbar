// Package dashboard is the data layer of the server dashboard: it polls each service's HTTP API concurrently
// and aggregates results into a thread-safe snapshot for Ebitengine rendering. Any failed source only records an error without blocking the others.
package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ---------- Data models (one-to-one with each service API) ----------

// Endpoint is a single connection entry from portald /api/connections.
type Endpoint struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Path      string `json:"path"`
	Direction string `json:"direction"`
	Status    string `json:"status"` // up / degraded / down
	LatencyMS int64  `json:"latency_ms"`
	LastCheck string `json:"last_check"`
	LastOK    string `json:"last_ok"`
	Requests  int64  `json:"requests"`
	Failures  int64  `json:"failures"`
	Error     string `json:"error"`
}

// Connections is the full response from portald /api/connections.
type Connections struct {
	GeneratedAt string `json:"generated_at"`
	Center      string `json:"center"`
	Summary     struct {
		Total    int   `json:"total"`
		Online   int   `json:"online"`
		Offline  int   `json:"offline"`
		Requests int64 `json:"requests"`
		Failures int64 `json:"failures"`
	} `json:"summary"`
	Endpoints []Endpoint `json:"endpoints"`
}

// Machine is a single client machine from clientmgrd /api/machines.
type Machine struct {
	ID            string `json:"id"`
	IP            string `json:"ip"`
	Status        string `json:"status"` // online / offline
	LastHeartbeat string `json:"last_heartbeat"`
}

// UpdateProgress is the update progress of a single game package from layer3d.
type UpdateProgress struct {
	GameID     string  `json:"game_id"`
	GameCode   string  `json:"game_code"`
	GameName   string  `json:"game_name"`
	Version    string  `json:"version"`
	Status     string  `json:"status"` // pending/syncing/done/failed
	BytesDone  int64   `json:"bytes_done"`
	BytesTotal int64   `json:"bytes_total"`
	Percent    float64 `json:"percent"`
	Source     string  `json:"source"` // idc / peer
	ChunkDone  int     `json:"chunk_done"`
	ChunkTotal int     `json:"chunk_total"`
	Error      string  `json:"error"`
	UpdatedAt  string  `json:"updated_at"`
}

// LayerStatus is the layer3d /health response (layer3 P2P node status).
type LayerStatus struct {
	OK            bool            `json:"ok"`
	ServerID      string          `json:"server_id"`
	NodeID        string          `json:"node_id"`
	PeerAddr      string          `json:"peer_addr"`
	Peers         []string        `json:"peers"`
	IDCURL        string          `json:"idc_url"`
	ChunkSize     int64           `json:"chunk_size"`
	LastPoll      string          `json:"last_poll"`
	LastReport    string          `json:"last_report"`
	LastError     string          `json:"last_error"`
	DownloadsFrom map[string]int  `json:"downloads_from"` // idc/peer -> chunk count
	Progress      []UpdateProgress `json:"progress"`
}

// Snapshot is a complete snapshot: three data sources + their fetch errors + timestamp.
type Snapshot struct {
	Conns       *Connections
	ConnsErr    string
	Machines    []Machine
	MachinesErr string
	Layer       *LayerStatus
	LayerErr    string
	UpdatedAt   time.Time
}

// OnlineMachines returns the number of online clients in the snapshot.
func (s *Snapshot) OnlineMachines() (online, total int) {
	total = len(s.Machines)
	for _, m := range s.Machines {
		if m.Status == "online" {
			online++
		}
	}
	return
}

// ---------- Poller ----------

// Poller periodically polls the three data sources and maintains the latest snapshot.
type Poller struct {
	portalURL    string // portald base URL (/api/connections)
	clientmgrURL string // clientmgrd base URL (/api/machines)
	layerURL     string // layer3d base URL (/health)
	interval     time.Duration
	timeout      time.Duration

	client *http.Client

	mu   sync.Mutex
	snap Snapshot
}

func New(portalURL, clientmgrURL, layerURL string, interval, timeout time.Duration) *Poller {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &Poller{
		portalURL:    portalURL,
		clientmgrURL: clientmgrURL,
		layerURL:     layerURL,
		interval:     interval,
		timeout:      timeout,
		client:       &http.Client{Timeout: timeout},
	}
}

// Run is the polling loop; it exits when ctx is cancelled.
func (p *Poller) Run(ctx context.Context) {
	p.pollOnce()
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce()
		}
	}
}

// Get returns a copy of the current snapshot.
func (p *Poller) Get() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.snap
	return s
}

func (p *Poller) pollOnce() {
	var (
		wg       sync.WaitGroup
		conns    *Connections
		connsErr string
		machines []Machine
		machErr  string
		layer    *LayerStatus
		layerErr string
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		conns, connsErr = fetchJSON[*Connections](p.client, p.portalURL+"/api/connections")
	}()
	go func() {
		defer wg.Done()
		machines, machErr = fetchJSON[[]Machine](p.client, p.clientmgrURL+"/api/machines")
	}()
	go func() {
		defer wg.Done()
		layer, layerErr = fetchJSON[*LayerStatus](p.client, p.layerURL+"/health")
	}()
	wg.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.snap.Conns, p.snap.ConnsErr = conns, connsErr
	p.snap.Machines, p.snap.MachinesErr = machines, machErr
	p.snap.Layer, p.snap.LayerErr = layer, layerErr
	p.snap.UpdatedAt = time.Now()
}

// fetchJSON performs a generic GET + decode; returns an error on non-200 or parse failure.
func fetchJSON[T any](client *http.Client, url string) (T, string) {
	var zero T
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return zero, err.Error()
	}
	resp, err := client.Do(req)
	if err != nil {
		return zero, err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return zero, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return zero, fmt.Sprintf("解析失败: %v", err)
	}
	return out, ""
}
