package downloader

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"netbar-common/httpclient"
	"netbar-common/httpx"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Config holds the downloader's startup parameters.
type Config struct {
	NodeID      string        // this node's ID (defaults to machine name or random)
	PeerAddr    string        // this node's P2P listen address, e.g. :19210
	PortalURL   string        // store server address (patch config/files are proxied through it)
	Peers       []string      // peer addresses on the same subnet, e.g. http://10.0.0.12:19210
	Poll        time.Duration // patch config fetch interval, default 1 hour
	DataDir     string        // state and patch cache directory
	Store       *PatchStore   // applied-patch state DB
	FileBaseURL string        // patch file download base URL (defaults to PortalURL)
}

// Downloader is the core of the patcher.
type Downloader struct {
	mu       sync.RWMutex
	cfg      Config
	store    *PatchStore
	client   *http.Client
	cacheDir string // zip cache directory (also the P2P sharing source)
	applyDir string // patch extraction target directory
	status   Status
	started  time.Time
}

// New creates the downloader.
func New(cfg Config) (*Downloader, error) {
	if cfg.Poll <= 0 {
		cfg.Poll = time.Hour
	}
	if cfg.PortalURL == "" {
		cfg.PortalURL = "http://127.0.0.1:19001"
	}
	cfg.PortalURL = trimSlash(cfg.PortalURL)
	if cfg.FileBaseURL == "" {
		cfg.FileBaseURL = cfg.PortalURL
	}
	cfg.FileBaseURL = trimSlash(cfg.FileBaseURL)
	if cfg.NodeID == "" {
		cfg.NodeID = fmt.Sprintf("node-%d", time.Now().UnixNano()%100000)
	}
	if cfg.PeerAddr == "" {
		cfg.PeerAddr = ":19210"
	}
	cacheDir := filepath.Join(cfg.DataDir, "cache")
	applyDir := filepath.Join(cfg.DataDir, "applied")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(applyDir, 0o755); err != nil {
		return nil, err
	}
	d := &Downloader{
		cfg: cfg, store: cfg.Store,
		client:   httpclient.NoProxy(20 * time.Second),
		cacheDir: cacheDir, applyDir: applyDir,
		started: time.Now(),
	}
	d.status = Status{
		OK: true, NodeID: cfg.NodeID, PeerAddr: cfg.PeerAddr,
		Peers: cfg.Peers, DownloadsFrom: map[string]int{},
	}
	return d, nil
}

// Status returns a snapshot of the runtime state.
func (d *Downloader) Status() Status {
	d.mu.RLock()
	s := d.status
	d.mu.RUnlock()
	applied, err := d.store.Applied()
	if err == nil {
		s.Applied = applied
	}
	return s
}

// Handler returns the P2P node's HTTP routes: /health, /api/ping, /api/patch/{id}.
func (d *Downloader) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, d.Status())
	})
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, d.peerInfo())
	})
	mux.HandleFunc("GET /api/patch/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		path := d.cachedPath(id)
		data, err := os.ReadFile(path)
		if err != nil {
			httpx.WriteJSON(w, 404, map[string]string{"error": "patch not cached"})
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		_, _ = w.Write(data)
	})
	return mux
}

// peerInfo builds this node's self-description, listing cached patches as id@hash.
func (d *Downloader) peerInfo() PeerInfo {
	applied, _ := d.store.Applied()
	ids := make([]string, 0, len(applied))
	for _, a := range applied {
		if a.Hash != "" {
			ids = append(ids, a.ID+"@"+a.Hash)
		} else {
			ids = append(ids, a.ID)
		}
	}
	return PeerInfo{NodeID: d.cfg.NodeID, Addr: d.cfg.PeerAddr, Patches: ids, UpTimeS: int64(time.Since(d.started).Seconds())}
}

// Run is the resident loop: poll once at startup, then every Poll interval.
func (d *Downloader) Run() {
	log.Printf("[patchd] 启动 node=%s peer=%s portal=%s poll=%v", d.cfg.NodeID, d.cfg.PeerAddr, d.cfg.PortalURL, d.cfg.Poll)
	if err := d.PollOnce(); err != nil {
		log.Printf("[patchd] 首次拉取补丁配置失败（将重试）: %v", err)
	}
	t := time.NewTicker(d.cfg.Poll)
	defer t.Stop()
	for range t.C {
		if err := d.PollOnce(); err != nil {
			log.Printf("[patchd] 拉取补丁配置失败: %v", err)
		}
	}
}

// PollOnce fetches patch config once and downloads/applies all effective patches as needed.
func (d *Downloader) PollOnce() error {
	cfg, err := d.fetchConfig()
	if err != nil {
		d.setErr(err.Error())
		return err
	}
	d.mu.Lock()
	d.status.LastPoll = time.Now().UTC().Format(time.RFC3339)
	d.status.LastError = ""
	d.mu.Unlock()

	// Probe peer caches first to build a patch-source index.
	peerCache := d.discoverPeers(cfg.Patches)

	for _, p := range cfg.Patches {
		if !p.Enabled {
			continue
		}
		if d.store.IsApplied(p.ID, p.Hash) {
			continue // already applied with the current hash
		}
		if err := d.applyPatch(p, peerCache); err != nil {
			d.setErr(fmt.Sprintf("补丁 %s 应用失败: %v", p.ID, err))
			log.Printf("[patchd] 补丁 %s 应用失败: %v", p.ID, err)
			// A single patch failure doesn't block the others.
			continue
		}
		log.Printf("[patchd] 已应用补丁 %s (%s)", p.ID, p.Name)
	}
	return nil
}

// fetchConfig fetches patch config from portald.
func (d *Downloader) fetchConfig() (*PatchConfig, error) {
	resp, err := d.client.Get(d.cfg.PortalURL + "/api/patches/config")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("补丁配置 HTTP %d", resp.StatusCode)
	}
	var cfg PatchConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// discoverPeers pings all peers concurrently and returns a source index of patchID@hash -> peerAddr.
func (d *Downloader) discoverPeers(patches []PatchRecord) map[string]string {
	index := map[string]string{}
	if len(d.cfg.Peers) == 0 {
		return index
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, addr := range d.cfg.Peers {
		addr = trimSlash(addr)
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			resp, err := d.client.Get(a + "/api/ping")
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			var info PeerInfo
			if json.NewDecoder(resp.Body).Decode(&info) != nil {
				return
			}
			mu.Lock()
			for _, tag := range info.Patches {
				if _, exists := index[tag]; !exists {
					index[tag] = a
				}
			}
			mu.Unlock()
		}(addr)
	}
	wg.Wait()
	return index
}

// applyPatch downloads one patch: try P2P peers first, fall back to portald on failure; verify hash; extract; record.
func (d *Downloader) applyPatch(p PatchRecord, peerCache map[string]string) error {
	tag := p.ID
	if p.Hash != "" {
		tag = p.ID + "@" + p.Hash
	}
	var data []byte
	var src string
	if peer, ok := peerCache[tag]; ok {
		b, err := d.download(peer + "/api/patch/" + p.ID)
		if err == nil && checksum(b) == p.Hash {
			data, src = b, "peer"
		}
	}
	if data == nil {
		// Fall back to the source: IDC files proxied through portald.
		b, err := d.download(d.cfg.FileBaseURL + "/api/files/" + p.ZipID)
		if err != nil {
			return err
		}
		if p.Hash != "" && checksum(b) != p.Hash {
			return fmt.Errorf("补丁 %s hash 校验失败", p.ID)
		}
		data, src = b, "portal"
	}
	d.incDownload(src)

	// Write to cache (so this node can share it as a P2P source).
	if err := os.WriteFile(d.cachedPath(p.ID), data, 0o644); err != nil {
		return err
	}
	// Extract into applied/<id>/.
	target := filepath.Join(d.applyDir, p.ID)
	if err := unzip(data, target); err != nil {
		return fmt.Errorf("解压失败: %v", err)
	}
	if err := d.store.MarkApplied(AppliedPatch{
		ID: p.ID, Code: p.Code, Hash: p.Hash, ZipID: p.ZipID, AppliedAt: time.Now().UTC().Format(time.RFC3339), ExtractTo: target,
	}); err != nil {
		return err
	}
	d.reportApplied(p, src)
	return nil
}

// reportApplied pushes the apply result to portald so the workbench can track version distribution (best-effort).
func (d *Downloader) reportApplied(p PatchRecord, src string) {
	body, _ := json.Marshal(map[string]any{
		"id": p.ID, "code": p.Code, "hash": p.Hash, "zip_id": p.ZipID,
		"node_id": d.cfg.NodeID, "source": src, "applied_at": time.Now().UTC().Format(time.RFC3339), "ok": true,
	})
	resp, err := d.client.Post(d.cfg.PortalURL+"/api/patches/apply-result", "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("[patchd] 上报应用结果失败: HTTP %d (patch %s)", resp.StatusCode, p.ID)
	}
}

// cachedPath returns the cached zip path for a patch.
func (d *Downloader) cachedPath(id string) string {
	return filepath.Join(d.cacheDir, sanitize(id)+".zip")
}

// download fetches a file's bytes.
func (d *Downloader) download(url string) ([]byte, error) {
	resp, err := d.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载 %s HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// unzip extracts zip bytes into a target directory, blocking path traversal.
func unzip(data []byte, target string) error {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		name := filepath.Clean(f.Name)
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue // skip path-traversal entries
		}
		path := filepath.Join(target, name)
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(path, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			continue
		}
		_, _ = io.Copy(out, rc)
		out.Close()
		rc.Close()
	}
	return nil
}

// checksum computes the SHA-256 hex digest.
func checksum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (d *Downloader) incDownload(src string) {
	d.mu.Lock()
	d.status.DownloadsFrom[src]++
	d.mu.Unlock()
}

func (d *Downloader) setErr(msg string) {
	d.mu.Lock()
	d.status.LastError = msg
	d.mu.Unlock()
}

func trimSlash(s string) string {
	for len(s) > 1 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return s
}

func sanitize(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
}

// sortedKeys is for diagnostics: stable ordering of map keys.
func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
