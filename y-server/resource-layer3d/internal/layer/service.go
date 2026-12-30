package layer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"netbar-common/archive"
	"netbar-common/httpclient"
	"netbar-common/httpx"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config holds the startup parameters of a layer3 node.
type Config struct {
	ServerID       string
	Secret         string
	Name           string
	Version        string
	IDCURL         string
	PeerAddr       string
	PeerURL        string // advertised base URL used by the IDC P2P relay (empty = derived from PeerAddr)
	Peers          []string
	DataDir        string
	ChunkSize      int64
	Poll           time.Duration
	ReportInterval time.Duration
	Store          *Store
}

// Service is the main body of a layer3 node.
type Service struct {
	mu       sync.RWMutex
	cfg      Config
	store    *Store
	client   *http.Client
	token    string
	cacheDir string // full zip cache (also serves as a P2P source)
	partDir  string // temporary files for resumable downloads
	gamesDir string // extraction/install directory
	status   Status
	started  time.Time
	polling  bool // a PollOnce run (ticker or manual retry) is in flight
}

// New creates a layer3 node.
func New(cfg Config) (*Service, error) {
	if cfg.IDCURL == "" {
		cfg.IDCURL = "http://127.0.0.1:21000"
	}
	cfg.IDCURL = trimSlash(cfg.IDCURL)
	if cfg.PeerAddr == "" {
		cfg.PeerAddr = ":22004"
	}
	cfg.PeerURL = derivePeerURL(cfg.PeerURL, cfg.PeerAddr)
	if cfg.ChunkSize <= 0 {
		cfg.ChunkSize = 4 << 20 // 4MB
	}
	if cfg.Poll <= 0 {
		cfg.Poll = 10 * time.Minute
	}
	if cfg.ReportInterval <= 0 {
		cfg.ReportInterval = 30 * time.Second
	}
	if cfg.ServerID == "" {
		cfg.ServerID = "server-01"
	}
	if cfg.Secret == "" {
		cfg.Secret = "netbar-secret"
	}
	if abs, err := filepath.Abs(cfg.DataDir); err == nil {
		cfg.DataDir = abs
	}
	cacheDir := filepath.Join(cfg.DataDir, "cache")
	partDir := filepath.Join(cfg.DataDir, "parts")
	gamesDir := filepath.Join(cfg.DataDir, "games")
	for _, d := range []string{cacheDir, partDir, gamesDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	s := &Service{
		cfg: cfg, store: cfg.Store,
		client:   httpclient.NoProxy(30 * time.Second),
		cacheDir: cacheDir, partDir: partDir, gamesDir: gamesDir,
		started: time.Now(),
	}
	s.status = Status{
		OK: true, Module: "resource-layer3d", ServerID: cfg.ServerID, Version: cfg.Version, NodeID: cfg.ServerID,
		PeerAddr: cfg.PeerAddr, Peers: cfg.Peers, IDCURL: cfg.IDCURL,
		RelayServer: cfg.IDCURL, RelayAnnounced: []string{},
		ChunkSize: cfg.ChunkSize, DownloadsFrom: map[string]int{},
	}
	return s, nil
}

// Handler returns the P2P node's HTTP routes.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { httpx.WriteJSON(w, 200, s.Status()) })
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { httpx.WriteJSON(w, 200, s.peerInfo()) })
	// P2P chunk service: ?chunk=chunk size, path /api/piece/{gameID}/{idx}
	mux.HandleFunc("GET /api/piece/{gameID}/{idx}", s.handlePiece)
	// Retry failed packages: reset them to pending and kick off an immediate poll.
	// No body / {} retries every failed game; {"game_id":"xxx"} retries only that game.
	mux.HandleFunc("POST /api/retry", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			GameID string `json:"game_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
			return
		}
		n, err := s.store.ResetFailed(req.GameID)
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.pollOnceGuarded(true) // never block the response on a poll
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "retried": n})
	})
	return mux
}

// Status returns a snapshot of the running status.
func (s *Service) Status() Status {
	s.mu.RLock()
	out := s.status
	s.mu.RUnlock()
	if p, err := s.store.ProgressAll(); err == nil {
		out.Progress = p
	}
	return out
}

// peerInfo lists the game packages this node fully owns (id@hash).
func (s *Service) peerInfo() PeerInfo {
	tags := []string{}
	for _, p := range s.cachedPackages() {
		tag := p.GameID
		if p.Hash != "" {
			tag += "@" + p.Hash
		}
		tags = append(tags, tag)
	}
	return PeerInfo{NodeID: s.cfg.ServerID, Addr: s.cfg.PeerAddr, Packages: tags, UpTimeS: int64(time.Since(s.started).Seconds())}
}

// cachedPackages derives fully owned packages from installed_games / sync_progress.
// It uses progress rows with status=done and a non-empty install_dir as the seed list.
func (s *Service) cachedPackages() []Progress {
	list, _ := s.store.ProgressAll()
	out := []Progress{}
	for _, p := range list {
		if p.Status == "done" && p.InstallDir != "" {
			out = append(out, p)
		}
	}
	return out
}

// handlePiece slices one chunk from this node's cached zip and returns it to a peer.
func (s *Service) handlePiece(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("gameID")
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil || idx < 0 {
		http.Error(w, "bad idx", 400)
		return
	}
	chunk := s.cfg.ChunkSize
	if q := r.URL.Query().Get("chunk"); q != "" {
		if n, e := strconv.ParseInt(q, 10, 64); e == nil && n > 0 {
			chunk = n
		}
	}
	data, err := os.ReadFile(s.cachedPath(id))
	if err != nil {
		http.Error(w, "package not cached", 404)
		return
	}
	start := int64(idx) * chunk
	if start >= int64(len(data)) {
		http.Error(w, "chunk out of range", http.StatusRequestedRangeNotSatisfiable)
		return
	}
	end := start + chunk
	if end > int64(len(data)) {
		end = int64(len(data))
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(end-start))
	_, _ = w.Write(data[start:end])
}

// Run is long-lived: log in to IDC first, then poll the game manifest and report progress periodically.
func (s *Service) Run() error {
	if err := s.login(); err != nil {
		return fmt.Errorf("登录 IDC 失败: %w", err)
	}
	log.Printf("[layer3d] 已登录 IDC server=%s idc=%s peer=%s chunk=%d", s.cfg.ServerID, s.cfg.IDCURL, s.cfg.PeerAddr, s.cfg.ChunkSize)
	if err := s.PollOnce(); err != nil {
		log.Printf("[layer3d] 首次拉取游戏清单失败（将重试）: %v", err)
	}
	if err := s.ReportOnce(); err != nil {
		log.Printf("[layer3d] 首次上报进度失败（将重试）: %v", err)
	}
	pollT := time.NewTicker(s.cfg.Poll)
	reportT := time.NewTicker(s.cfg.ReportInterval)
	defer pollT.Stop()
	defer reportT.Stop()
	for {
		select {
		case <-pollT.C:
			s.pollOnceGuarded(false)
		case <-reportT.C:
			if err := s.ReportOnce(); err != nil {
				log.Printf("[layer3d] 上报进度失败: %v", err)
			}
			if err := s.announceRelay(); err != nil {
				log.Printf("[layer3d] 向 IDC 中继注册失败（忽略）: %v", err)
			}
		}
	}
}

// login registers/logs in with IDC and obtains a server token (shares the login flow with portal-ui).
func (s *Service) login() error {
	body := map[string]any{
		"server_id": s.cfg.ServerID, "secret": s.cfg.Secret,
		"name": s.cfg.Name, "version": s.cfg.Version,
	}
	data, _ := json.Marshal(body)
	resp, err := s.client.Post(s.cfg.IDCURL+"/api/server/login", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	if !out.OK || out.Token == "" {
		return fmt.Errorf("IDC 未返回 token")
	}
	s.mu.Lock()
	s.token = out.Token
	s.mu.Unlock()
	return nil
}

// PollOnce fetches the game package manifest once and syncs each package.
func (s *Service) PollOnce() error {
	cfg, err := s.fetchConfig()
	if err != nil {
		s.setErr(err.Error())
		return err
	}
	s.mu.Lock()
	s.status.LastPoll = time.Now().UTC().Format(time.RFC3339)
	s.status.LastError = ""
	if cfg.ChunkSize > 0 && cfg.ChunkSize != s.cfg.ChunkSize {
		s.cfg.ChunkSize = cfg.ChunkSize
		s.status.ChunkSize = cfg.ChunkSize
	}
	s.mu.Unlock()

	peerCache := s.discoverPeers(cfg.Packages)
	relayCache := s.discoverRelayPeers()
	// Publish our own cached packages to the IDC relay directory so other stores can relay chunks from us.
	if err := s.announceRelay(); err != nil {
		log.Printf("[layer3d] 向 IDC 中继注册失败（忽略）: %v", err)
	}
	for _, p := range cfg.Packages {
		if s.store.Installed(p.ID, p.Hash) {
			// Metadata (name/platform/version/code) may change on IDC without changing the file hash;
			// refresh the stored progress so /health and portal-ui show the latest catalog info.
			if prev, err := s.store.GetProgress(p.ID); err == nil {
				if prev.GameName != p.Name || prev.Platform != p.Platform || prev.Version != p.Version || prev.GameCode != p.Code {
					prev.GameName, prev.Platform, prev.Version, prev.GameCode = p.Name, p.Platform, p.Version, p.Code
					prev.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
					_ = s.store.SaveProgress(*prev)
				}
			}
			continue
		}
		if err := s.syncPackage(p, peerCache, relayCache); err != nil {
			s.setErr(fmt.Sprintf("游戏 %s 同步失败: %v", p.ID, err))
			log.Printf("[layer3d] 游戏 %s 同步失败: %v", p.ID, err)
			_ = s.store.SaveProgress(Progress{
				ServerID: s.cfg.ServerID, GameID: p.ID, GameCode: p.Code, GameName: p.Name, Platform: p.Platform, Version: p.Version,
				Hash: p.Hash, Status: "failed", BytesTotal: p.Size,
				ChunkTotal: int((p.Size + s.cfg.ChunkSize - 1) / s.cfg.ChunkSize),
				Error:      err.Error(), UpdatedAt: time.Now().UTC().Format(time.RFC3339),
			})
			continue
		}
		log.Printf("[layer3d] 游戏 %s v%s 同步完成", p.Name, p.Version)
		if err := s.announceRelay(); err != nil {
			log.Printf("[layer3d] 同步后向 IDC 中继注册失败（忽略）: %v", err)
		}
	}
	return nil
}

// pollOnceGuarded starts PollOnce only when no other poll is in flight, so a
// manual retry cannot overlap the periodic ticker. When async is true the poll
// runs in a goroutine and the caller returns immediately.
func (s *Service) pollOnceGuarded(async bool) bool {
	s.mu.Lock()
	if s.polling {
		s.mu.Unlock()
		return false
	}
	s.polling = true
	s.mu.Unlock()
	run := func() {
		defer func() {
			s.mu.Lock()
			s.polling = false
			s.mu.Unlock()
		}()
		if err := s.PollOnce(); err != nil {
			s.setErr(err.Error())
		}
	}
	if async {
		go run()
	} else {
		run()
	}
	return true
}

// fetchConfig fetches the game package config manifest from IDC.
func (s *Service) fetchConfig() (*PackageConfig, error) {
	resp, err := s.client.Get(s.cfg.IDCURL + "/api/game-packages/config")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("游戏清单 HTTP %d", resp.StatusCode)
	}
	var cfg PackageConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ensureToken returns the IDC server token, logging in when none is cached yet.
func (s *Service) ensureToken() (string, error) {
	s.mu.RLock()
	token := s.token
	s.mu.RUnlock()
	if token != "" {
		return token, nil
	}
	if err := s.login(); err != nil {
		return "", err
	}
	s.mu.RLock()
	token = s.token
	s.mu.RUnlock()
	return token, nil
}

// announceRelay registers this node's own cached packages (id@hash) with the IDC relay server.
func (s *Service) announceRelay() error {
	token, err := s.ensureToken()
	if err != nil {
		return err
	}
	tags := []string{}
	for _, p := range s.cachedPackages() {
		tag := p.GameID
		if p.Hash != "" {
			tag += "@" + p.Hash
		}
		tags = append(tags, tag)
	}
	s.mu.Lock()
	s.status.RelayAnnounced = tags
	s.mu.Unlock()
	body := map[string]any{"server_id": s.cfg.ServerID, "addr": s.cfg.PeerURL, "packages": tags}
	data, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", s.cfg.IDCURL+"/api/server/relay/announce", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Server-Token", token)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

// discoverRelayPeers asks IDC (the P2P relay server) which other stores own packages.
func (s *Service) discoverRelayPeers() map[string]RelayNode {
	index := map[string]RelayNode{}
	q := url.Values{}
	q.Set("exclude", s.cfg.ServerID)
	resp, err := s.client.Get(s.cfg.IDCURL + "/api/server/relay/peers?" + q.Encode())
	if err != nil {
		log.Printf("[layer3d] 查询 IDC 中继节点失败（降级为仅 IDC 下载）: %v", err)
		return index
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return index
	}
	var out struct {
		Peers []RelayNode `json:"peers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return index
	}
	for _, node := range out.Peers {
		if node.ServerID == "" || node.ServerID == s.cfg.ServerID || node.Addr == "" {
			continue
		}
		for _, tag := range node.Packages {
			if _, exists := index[tag]; !exists {
				index[tag] = node
			}
		}
	}
	s.mu.Lock()
	s.status.RelayPeers = len(out.Peers)
	s.mu.Unlock()
	return index
}

func relayHasPackage(index map[string]RelayNode, p GamePackage) bool {
	if p.Hash != "" {
		_, ok := index[p.ID+"@"+p.Hash]
		return ok
	}
	for tag := range index {
		if tag == p.ID || strings.HasPrefix(tag, p.ID+"@") {
			return true
		}
	}
	return false
}

// discoverPeers pings all peers concurrently and builds a gameID@hash -> peerURL index.
func (s *Service) discoverPeers(pkgs []GamePackage) map[string]string {
	index := map[string]string{}
	if len(s.cfg.Peers) == 0 {
		return index
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, addr := range s.cfg.Peers {
		addr = trimSlash(addr)
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			resp, err := s.client.Get(a + "/api/ping")
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				return
			}
			var info PeerInfo
			if json.NewDecoder(resp.Body).Decode(&info) != nil {
				return
			}
			mu.Lock()
			for _, tag := range info.Packages {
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

// syncPackage syncs one game package: chunked download with resume + P2P first + verify + extract + launch config.
func (s *Service) syncPackage(p GamePackage, peerCache map[string]string, relayCache map[string]RelayNode) error {
	if p.Size <= 0 {
		return fmt.Errorf("包大小无效")
	}
	chunk := s.cfg.ChunkSize
	total := int((p.Size + chunk - 1) / chunk)

	// Version/hash changed: clear old resume records and temporary files.
	prev, _ := s.store.GetProgress(p.ID)
	if prev != nil && prev.Hash != p.Hash {
		_ = s.store.ClearChunks(p.ID)
		_ = os.Remove(s.partPath(p.ID))
	}

	partPath := s.partPath(p.ID)
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(p.Size); err != nil {
		return err
	}

	// Choose source: direct P2P peer > IDC relay (P2P through IDC) > IDC Range.
	peer := ""
	if p.Hash != "" {
		peer = peerCache[p.ID+"@"+p.Hash]
	}
	relayOK := relayHasPackage(relayCache, p)
	source := "idc"
	if peer != "" {
		source = "peer"
	} else if relayOK {
		source = "relay"
	}

	done := s.store.DoneChunkCount(p.ID)
	pb := Progress{
		ServerID: s.cfg.ServerID, GameID: p.ID, GameCode: p.Code, GameName: p.Name, Platform: p.Platform, Version: p.Version,
		Hash: p.Hash, Status: "syncing", BytesTotal: p.Size, Source: source,
		ChunkDone: done, ChunkTotal: total, UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	pb.BytesDone = int64(done) * chunk
	if pb.BytesDone > p.Size {
		pb.BytesDone = p.Size
	}
	pb.Percent = float64(pb.BytesDone) / float64(p.Size) * 100
	_ = s.store.SaveProgress(pb)

	for i := 0; i < total; i++ {
		if s.store.ChunkDone(p.ID, i) {
			continue
		}
		start := int64(i) * chunk
		end := start + chunk
		if end > p.Size {
			end = p.Size
		}
		block, used, err := s.fetchChunk(p, peer, relayOK, start, end-1, chunk)
		if err != nil {
			return fmt.Errorf("分块 %d/%d 下载失败: %w", i+1, total, err)
		}
		if int64(len(block)) != end-start {
			return fmt.Errorf("分块 %d 长度不符", i)
		}
		if _, err := f.WriteAt(block, start); err != nil {
			return err
		}
		if err := s.store.MarkChunk(p.ID, i); err != nil {
			return err
		}
		pb.Source = used
		s.incDownload(used)
		pb.BytesDone += int64(len(block))
		pb.ChunkDone++
		pb.Percent = float64(pb.BytesDone) / float64(p.Size) * 100
		pb.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		_ = s.store.SaveProgress(pb)
	}

	// The file must be closed after writing: an open file cannot be renamed on Windows.
	if err := f.Close(); err != nil {
		return err
	}

	// Verify the hash of the whole package (whether from IDC or P2P).
	if p.Hash != "" {
		sum, err := hashFile(partPath)
		if err != nil {
			return err
		}
		if sum != p.Hash {
			return fmt.Errorf("整包 hash 校验失败（期望 %s，实际 %s）", p.Hash, sum)
		}
	}

	// Promote the temp file into the cache for P2P sharing, then extract and install.
	cached := s.cachedPath(p.ID)
	if err := os.Rename(partPath, cached); err != nil {
		return err
	}
	installDir := filepath.Join(s.gamesDir, safeName(p.ID))
	data, err := os.ReadFile(cached)
	if err != nil {
		return err
	}
	if err := archive.Unzip(data, installDir); err != nil {
		return fmt.Errorf("解压失败: %v", err)
	}
	// If IDC did not configure an exe path, look for one in the install directory (including one subdirectory level).
	launch := p.Launch
	if launch.Exe == "" {
		launch.Exe = findExe(installDir)
	}
	if err := writeLaunchConfig(installDir, launch); err != nil {
		return fmt.Errorf("写启动配置失败: %v", err)
	}
	if err := s.store.MarkInstalled(p.ID, p.Hash, installDir); err != nil {
		return err
	}
	pb.Status = "done"
	pb.Percent = 100
	pb.BytesDone = p.Size
	pb.InstallDir = installDir
	pb.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	pb.Error = ""
	return s.store.SaveProgress(pb)
}

// fetchChunk tries a direct P2P peer, then the IDC relay (P2P through IDC), then IDC Range.
// It returns the chunk bytes and the source actually used (peer/relay/idc).
func (s *Service) fetchChunk(p GamePackage, peer string, relayOK bool, start, end, chunk int64) ([]byte, string, error) {
	if peer != "" {
		u := fmt.Sprintf("%s/api/piece/%s/%d?chunk=%d", peer, p.ID, start/chunk, chunk)
		if b, err := s.downloadBytes(u); err == nil && int64(len(b)) == end-start+1 {
			return b, "peer", nil
		}
	}
	if relayOK {
		q := url.Values{}
		q.Set("chunk", strconv.FormatInt(chunk, 10))
		q.Set("hash", p.Hash)
		q.Set("exclude", s.cfg.ServerID)
		u := fmt.Sprintf("%s/api/server/relay/piece/%s/%d?%s", s.cfg.IDCURL, url.PathEscape(p.ID), start/chunk, q.Encode())
		if b, err := s.downloadBytes(u); err == nil && int64(len(b)) == end-start+1 {
			return b, "relay", nil
		}
	}
	// Fall back to IDC: Range request to the file endpoint, with resume support.
	fileURL := fmt.Sprintf("%s/api/files/%s", s.cfg.IDCURL, p.ID)
	req, err := http.NewRequest("GET", fileURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("IDC Range HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusOK && int64(len(b)) > end-start+1 {
		// When IDC does not support Range it returns the whole package: slice it locally.
		if start >= int64(len(b)) {
			return nil, "", fmt.Errorf("range 起点越界")
		}
		stop := end + 1
		if stop > int64(len(b)) {
			stop = int64(len(b))
		}
		return b[start:stop], "idc", nil
	}
	return b, "idc", nil
}

// ReportOnce reports all local game update progress to IDC.
func (s *Service) ReportOnce() error {
	s.mu.RLock()
	token := s.token
	s.mu.RUnlock()
	if token == "" {
		if err := s.login(); err != nil {
			return err
		}
		s.mu.RLock()
		token = s.token
		s.mu.RUnlock()
	}
	list, err := s.store.ProgressAll()
	if err != nil {
		return err
	}
	batch := ReportBatch{ServerID: s.cfg.ServerID, Version: s.cfg.Version, Reports: list, UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
	data, _ := json.Marshal(batch)
	req, _ := http.NewRequest("POST", s.cfg.IDCURL+"/api/server/game-progress", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Server-Token", token)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("上报 HTTP %d: %s", resp.StatusCode, string(b))
	}
	s.mu.Lock()
	s.status.LastReport = batch.UpdatedAt
	s.mu.Unlock()
	return nil
}

// ===== Utility functions =====

func (s *Service) cachedPath(id string) string { return filepath.Join(s.cacheDir, safeName(id)+".zip") }
func (s *Service) partPath(id string) string   { return filepath.Join(s.partDir, safeName(id)+".part") }

func (s *Service) downloadBytes(url string) ([]byte, error) {
	resp, err := s.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (s *Service) incDownload(src string) {
	s.mu.Lock()
	s.status.DownloadsFrom[src]++
	s.mu.Unlock()
}

func (s *Service) setErr(msg string) {
	s.mu.Lock()
	s.status.LastError = msg
	s.mu.Unlock()
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func findExe(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			return e.Name()
		}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub, err := os.ReadDir(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		for _, f := range sub {
			if !f.IsDir() && strings.EqualFold(filepath.Ext(f.Name()), ".exe") {
				return filepath.Join(e.Name(), f.Name())
			}
		}
	}
	return ""
}

// writeLaunchConfig writes launch.json in the game root (the launch config is delivered with the package).
func writeLaunchConfig(dir string, cfg LaunchConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "launch.json"), b, 0o644)
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}

func derivePeerURL(peerURL, peerAddr string) string {
	if strings.TrimSpace(peerURL) != "" {
		return trimSlash(strings.TrimSpace(peerURL))
	}
	peerAddr = strings.TrimSpace(peerAddr)
	if peerAddr == "" {
		return "http://127.0.0.1:22004"
	}
	if strings.Contains(peerAddr, "://") {
		return trimSlash(peerAddr)
	}
	if strings.HasPrefix(peerAddr, ":") {
		return "http://127.0.0.1" + peerAddr
	}
	if strings.HasPrefix(peerAddr, "0.0.0.0:") {
		return "http://127.0.0.1:" + strings.TrimPrefix(peerAddr, "0.0.0.0:")
	}
	return "http://" + peerAddr
}

func trimSlash(s string) string {
	for len(s) > 1 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return s
}
