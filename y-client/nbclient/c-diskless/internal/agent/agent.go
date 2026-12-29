// Package agent implements the client-side boot agent that consumes the
// disklessd HTTP block protocol: session mount, read cache, buffered diff
// write-back, automatic remount on session loss and graceful unmount.
package agent

import (
	"bytes"
	"container/list"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultChunkSize is only used before the first mount response arrives.
	DefaultChunkSize = int64(4) << 20
	maxResponseBytes = 512 << 20
)

// Config controls the agent. Zero values are replaced with practical defaults
// by New unless explicitly documented as disabled.
type Config struct {
	Diskless       string
	MachineID      string
	Image          string
	CacheMB        int
	FlushInterval  time.Duration
	RetryCount     int
	RetryInterval  time.Duration
	RequestTimeout time.Duration
	AutoMount      bool
	UnmountOnExit  bool
	Version        string
	ISCSIAddr      string
	ISCSIIQN       string
}

// Session mirrors the session payload returned by disklessd POST /api/session.
type Session struct {
	ID        string `json:"id"`
	MachineID string `json:"machine_id"`
	Image     string `json:"image"`
	ImageSize int64  `json:"image_size"`
	ChunkSize int64  `json:"chunk_size"`
	CreatedAt string `json:"created_at,omitempty"`
	Group     string `json:"group,omitempty"`
}

// Stats are cumulative counters exposed by GET /api/status.
type Stats struct {
	Mounts         int64 `json:"mounts"`
	Remounts       int64 `json:"remounts"`
	Unmounts       int64 `json:"unmounts"`
	Resets         int64 `json:"resets"`
	Reads          int64 `json:"reads"`
	CacheHits      int64 `json:"cache_hits"`
	CacheMisses    int64 `json:"cache_misses"`
	Writes         int64 `json:"writes"`
	BufferedWrites int64 `json:"buffered_writes"`
	SyncedWrites   int64 `json:"synced_writes"`
	FlushedChunks  int64 `json:"flushed_chunks"`
	FlushErrors    int64 `json:"flush_errors"`
	BytesRead      int64 `json:"bytes_read"`
	BytesWritten   int64 `json:"bytes_written"`
}

// Status is the JSON view returned by the local proxy API.
type Status struct {
	OK            bool     `json:"ok"`
	Service       string   `json:"service"`
	Version       string   `json:"version"`
	Diskless      string   `json:"diskless"`
	MachineID     string   `json:"machine_id"`
	RequestedImg  string   `json:"requested_image,omitempty"`
	Mounted       bool     `json:"mounted"`
	Session       *Session `json:"session,omitempty"`
	ChunkSize     int64    `json:"chunk_size,omitempty"`
	Chunks        int64    `json:"chunks,omitempty"`
	CachedChunks  int      `json:"cached_chunks"`
	CacheBytes    int64    `json:"cache_bytes"`
	CacheMaxBytes int64    `json:"cache_max_bytes"`
	PendingChunks int      `json:"pending_chunks"`
	FlushInterval string   `json:"flush_interval"`
	Stats         Stats    `json:"stats"`
	LastError     string   `json:"last_error,omitempty"`
	UptimeS       int64    `json:"uptime_s"`
	ISCSIAddr     string   `json:"iscsi_addr,omitempty"`
	ISCSIIQN      string   `json:"iscsi_iqn,omitempty"`
}

// ClientError carries the HTTP status suggested for the local proxy API.
type ClientError struct {
	Code int
	Msg  string
}

func (e *ClientError) Error() string { return e.Msg }

func clientErr(code int, format string, args ...any) error {
	return &ClientError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

type cacheEntry struct {
	idx  int64
	data []byte
}

type mountResponse struct {
	OK        bool    `json:"ok"`
	Session   Session `json:"session"`
	ChunkSize int64   `json:"chunk_size"`
	Error     string  `json:"error"`
}

// Agent proxies block reads/writes from a local driver/proxy consumer to disklessd.
type Agent struct {
	cfg    Config
	client *http.Client

	startedAt time.Time

	// mountMu serializes upstream session creation/remount.
	mountMu sync.Mutex
	// flushMu serializes flush/reset/unmount so pending entries are not lost.
	flushMu sync.Mutex

	mu         sync.Mutex
	session    *Session
	cache      map[int64]*list.Element
	cacheOrder *list.List
	cacheBytes int64
	cacheMax   int64
	pending    map[int64][]byte
	stats      Stats
	lastError  string
}

// New builds an agent. RetryCount < 0 becomes 0; CacheMB <= 0 disables the read cache.
func New(cfg Config) *Agent {
	cfg.Diskless = strings.TrimRight(strings.TrimSpace(cfg.Diskless), "/")
	if cfg.Diskless == "" {
		cfg.Diskless = "http://127.0.0.1:22005"
	}
	cfg.MachineID = strings.TrimSpace(cfg.MachineID)
	if cfg.MachineID == "" {
		cfg.MachineID = "A01"
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 15 * time.Second
	}
	if cfg.RetryCount < 0 {
		cfg.RetryCount = 0
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = time.Second
	}
	if cfg.FlushInterval < 0 {
		cfg.FlushInterval = 0
	}
	cacheMax := int64(cfg.CacheMB) << 20
	if cfg.CacheMB <= 0 {
		cacheMax = 0
	}
	return &Agent{
		cfg:        cfg,
		client:     &http.Client{Timeout: cfg.RequestTimeout, Transport: &http.Transport{Proxy: nil}},
		startedAt:  time.Now(),
		cache:      map[int64]*list.Element{},
		cacheOrder: list.New(),
		cacheMax:   cacheMax,
		pending:    map[int64][]byte{},
	}
}

// Config returns a copy of the effective configuration.
func (a *Agent) Config() Config { return a.cfg }

// MachineID returns the configured machine ID.
func (a *Agent) MachineID() string { return a.cfg.MachineID }

// Run starts the background flush loop and optional boot mount. It blocks until ctx is done.
func (a *Agent) Run(ctx context.Context) {
	if a.cfg.AutoMount {
		go a.autoMountLoop(ctx)
	}
	if a.cfg.FlushInterval <= 0 {
		<-ctx.Done()
		return
	}
	interval := a.cfg.FlushInterval
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastLogged := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := a.Flush(ctx)
			if err != nil {
				if msg := err.Error(); msg != lastLogged && ctx.Err() == nil {
					log.Printf("[c-diskless] 定时回写失败（待写块 %d，将重试）: %v", n, err)
					lastLogged = msg
				}
				continue
			}
			if lastLogged != "" {
				log.Printf("[c-diskless] 回写恢复正常")
				lastLogged = ""
			}
		}
	}
}

func (a *Agent) autoMountLoop(ctx context.Context) {
	for {
		if _, err := a.ensureSession(ctx); err == nil {
			a.mu.Lock()
			sess := "?"
			if a.session != nil {
				sess = a.session.ID
			}
			a.mu.Unlock()
			log.Printf("[c-diskless] 启动挂载完成（session=%s）", sess)
			return
		} else if ctx.Err() == nil {
			log.Printf("[c-diskless] 启动挂载失败（%v），%s 后重试", err, a.cfg.RetryInterval)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.cfg.RetryInterval):
		}
	}
}

// Shutdown flushes pending writes and (by default) releases the session.
func (a *Agent) Shutdown(ctx context.Context) {
	if a.cfg.UnmountOnExit {
		if err := a.Unmount(ctx); err != nil {
			log.Printf("[c-diskless] 退出前解除挂载失败（会话已保留在无盘服务器）: %v", err)
			return
		}
		log.Printf("[c-diskless] 已回写差分并解除挂载")
		return
	}
	n, err := a.Flush(ctx)
	if err != nil {
		log.Printf("[c-diskless] 退出前回写失败（待写块 %d）: %v", n, err)
	} else if n > 0 {
		log.Printf("[c-diskless] 退出前已回写 %d 个脏块", n)
	}
}

// Status returns a point-in-time snapshot for health/diagnostics.
func (a *Agent) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := Status{
		OK:            true,
		Service:       "c-diskless",
		Version:       a.cfg.Version,
		Diskless:      a.cfg.Diskless,
		MachineID:     a.cfg.MachineID,
		RequestedImg:  a.cfg.Image,
		CachedChunks:  len(a.cache),
		CacheBytes:    a.cacheBytes,
		CacheMaxBytes: a.cacheMax,
		PendingChunks: len(a.pending),
		FlushInterval: a.cfg.FlushInterval.String(),
		Stats:         a.stats,
		LastError:     a.lastError,
		UptimeS:       int64(time.Since(a.startedAt).Seconds()),
		ISCSIAddr:     a.cfg.ISCSIAddr,
		ISCSIIQN:      a.cfg.ISCSIIQN,
	}
	if a.session != nil {
		s := *a.session
		st.Mounted = true
		st.Session = &s
		st.ChunkSize = s.ChunkSize
		if s.ChunkSize > 0 && s.ImageSize > 0 {
			st.Chunks = (s.ImageSize + s.ChunkSize - 1) / s.ChunkSize
		}
	}
	return st
}

// Mount mounts or reuses a session with explicit overrides (empty means config default).
func (a *Agent) Mount(ctx context.Context, machineID, image string) (Session, error) {
	machineID = strings.TrimSpace(machineID)
	if machineID == "" {
		machineID = a.cfg.MachineID
	}
	image = strings.TrimSpace(image)
	if image == "" {
		image = a.cfg.Image
	}
	a.mu.Lock()
	cur := a.session
	a.mu.Unlock()
	if cur != nil && cur.MachineID == machineID && (image == "" || cur.Image == image) {
		return *cur, nil
	}
	if cur != nil {
		if _, err := a.Flush(ctx); err != nil {
			return Session{}, err
		}
	}

	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	a.mu.Lock()
	cur = a.session
	a.mu.Unlock()
	if cur != nil && cur.MachineID == machineID && (image == "" || cur.Image == image) {
		return *cur, nil
	}
	sess, err := a.mountUpstream(ctx, machineID, image)
	if err != nil {
		a.setLastError(err.Error())
		return Session{}, err
	}
	old := cur
	a.adoptSession(sess)
	if old != nil && old.ID != sess.ID {
		_, _, _ = a.request(ctx, http.MethodDelete, "/api/session/"+url.PathEscape(old.ID), nil, "")
	}
	a.setLastError("")
	log.Printf("[c-diskless] 挂载成功 machine=%s image=%s session=%s chunk=%dB", sess.MachineID, sess.Image, sess.ID, sess.ChunkSize)
	return sess, nil
}

// ensureSession returns the active session, mounting with config defaults if needed.
func (a *Agent) ensureSession(ctx context.Context) (*Session, error) {
	a.mu.Lock()
	if a.session != nil {
		s := *a.session
		a.mu.Unlock()
		return &s, nil
	}
	a.mu.Unlock()

	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	a.mu.Lock()
	if a.session != nil {
		s := *a.session
		a.mu.Unlock()
		return &s, nil
	}
	a.mu.Unlock()

	sess, err := a.mountUpstream(ctx, a.cfg.MachineID, a.cfg.Image)
	if err != nil {
		a.setLastError(err.Error())
		return nil, err
	}
	a.adoptSession(sess)
	a.setLastError("")
	log.Printf("[c-diskless] 会话挂载 machine=%s image=%s session=%s", sess.MachineID, sess.Image, sess.ID)
	return &sess, nil
}

// remount replaces a lost session (404) with a fresh one, keeping pending writes.
func (a *Agent) remount(ctx context.Context, failedID string) (*Session, error) {
	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	a.mu.Lock()
	if a.session != nil && a.session.ID != failedID {
		s := *a.session
		a.mu.Unlock()
		return &s, nil
	}
	a.mu.Unlock()
	sess, err := a.mountUpstream(ctx, a.cfg.MachineID, a.cfg.Image)
	if err != nil {
		a.setLastError(err.Error())
		return nil, err
	}
	a.adoptSession(sess)
	if sess.ID != failedID {
		a.mu.Lock()
		a.stats.Remounts++
		a.mu.Unlock()
	}
	a.setLastError("")
	log.Printf("[c-diskless] 会话失效（旧 %s），已重新挂载（新 %s，待写块保留）", failedID, sess.ID)
	return &sess, nil
}

func (a *Agent) adoptSession(sess Session) {
	a.mu.Lock()
	defer a.mu.Unlock()
	changed := a.session == nil || a.session.ID != sess.ID
	if changed {
		a.clearCacheLocked()
		if a.session != nil && (a.session.MachineID != sess.MachineID || a.session.Image != sess.Image) {
			a.pending = map[int64][]byte{}
		}
		a.stats.Mounts++
	}
	cp := sess
	a.session = &cp
}

func (a *Agent) mountUpstream(ctx context.Context, machineID, image string) (Session, error) {
	payload, _ := json.Marshal(map[string]string{"machine_id": machineID, "image": image})
	var lastErr error
	for attempt := 0; attempt <= a.cfg.RetryCount; attempt++ {
		status, body, err := a.request(ctx, http.MethodPost, "/api/session", payload, "application/json")
		if err != nil {
			lastErr = clientErr(http.StatusServiceUnavailable, "disklessd 不可达: %v", err)
			if attempt < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
				continue
			}
			return Session{}, lastErr
		}
		if status == http.StatusOK {
			var out mountResponse
			if err := json.Unmarshal(body, &out); err != nil || out.Session.ID == "" || out.Session.ChunkSize <= 0 {
				return Session{}, clientErr(http.StatusBadGateway, "disklessd 挂载响应异常")
			}
			return out.Session, nil
		}
		msg := upstreamMessage(body)
		if status == http.StatusForbidden {
			return Session{}, clientErr(http.StatusForbidden, "无盘挂载被拒绝: %s", msg)
		}
		if status >= 500 && attempt < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
			lastErr = clientErr(http.StatusBadGateway, "disklessd 挂载失败: %s", msg)
			continue
		}
		return Session{}, clientErr(http.StatusBadGateway, "disklessd 挂载失败（HTTP %d）: %s", status, msg)
	}
	if lastErr == nil {
		lastErr = clientErr(http.StatusServiceUnavailable, "disklessd 不可达")
	}
	return Session{}, lastErr
}

// ReadChunk returns block idx, serving pending writes and the local cache first.
func (a *Agent) ReadChunk(ctx context.Context, idx int64) ([]byte, error) {
	if idx < 0 {
		return nil, clientErr(http.StatusBadRequest, "块号非法")
	}
	a.mu.Lock()
	if data, ok := a.pending[idx]; ok {
		a.stats.Reads++
		a.stats.CacheHits++
		a.mu.Unlock()
		return data, nil
	}
	if data, ok := a.cacheGetLocked(idx); ok {
		a.stats.Reads++
		a.stats.CacheHits++
		a.mu.Unlock()
		return data, nil
	}
	a.stats.Reads++
	a.stats.CacheMisses++
	a.mu.Unlock()

	data, err := a.readRemote(ctx, idx)
	if err != nil {
		a.setLastError(err.Error())
		return nil, err
	}
	a.mu.Lock()
	a.cachePutLocked(idx, data)
	a.stats.BytesRead += int64(len(data))
	a.mu.Unlock()
	a.setLastError("")
	return data, nil
}

func (a *Agent) readRemote(ctx context.Context, idx int64) ([]byte, error) {
	sess, err := a.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	remounted := false
	retries := 0
	for {
		path := fmt.Sprintf("/api/session/%s/chunk/%d", url.PathEscape(sess.ID), idx)
		status, body, err := a.request(ctx, http.MethodGet, path, nil, "")
		if err == nil && status == http.StatusOK {
			return body, nil
		}
		if err == nil && status == http.StatusNotFound {
			if remounted {
				return nil, clientErr(http.StatusBadGateway, "会话不存在（已重挂仍失败）: %s", upstreamMessage(body))
			}
			ns, rerr := a.remount(ctx, sess.ID)
			if rerr != nil {
				return nil, rerr
			}
			sess = ns
			remounted = true
			continue
		}
		if err == nil && status == http.StatusForbidden {
			return nil, clientErr(http.StatusForbidden, "无盘读取被拒绝: %s", upstreamMessage(body))
		}
		if err != nil || status >= 500 {
			if retries < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
				retries++
				continue
			}
			if err != nil {
				return nil, clientErr(http.StatusServiceUnavailable, "无盘读取失败（disklessd 不可达）: %v", err)
			}
			return nil, clientErr(http.StatusBadGateway, "无盘读取失败（HTTP %d）: %s", status, upstreamMessage(body))
		}
		return nil, clientErr(http.StatusBadGateway, "无盘读取失败（HTTP %d）: %s", status, upstreamMessage(body))
	}
}

// WriteChunk writes block idx. With FlushInterval > 0 the chunk is buffered and
// flushed in the background (coalescing repeated writes to the same block);
// otherwise the write is sent synchronously.
func (a *Agent) WriteChunk(ctx context.Context, idx int64, data []byte) error {
	if idx < 0 {
		return clientErr(http.StatusBadRequest, "块号非法")
	}
	if len(data) == 0 {
		return clientErr(http.StatusBadRequest, "块内容不能为空")
	}
	sess, err := a.ensureSession(ctx)
	if err != nil {
		return err
	}
	if sess.ChunkSize > 0 && int64(len(data)) > sess.ChunkSize {
		return clientErr(http.StatusBadRequest, "块大小超过分块大小 %d", sess.ChunkSize)
	}
	if sess.ChunkSize > 0 && sess.ImageSize > 0 && idx > (sess.ImageSize-1)/sess.ChunkSize {
		return clientErr(http.StatusBadRequest, "块号越界")
	}
	copyData := bytes.Clone(data)
	if a.cfg.FlushInterval > 0 {
		a.mu.Lock()
		a.pending[idx] = copyData
		a.cachePutLocked(idx, copyData)
		a.stats.Writes++
		a.stats.BufferedWrites++
		a.mu.Unlock()
		return nil
	}
	if err := a.writeRemote(ctx, idx, copyData); err != nil {
		a.setLastError(err.Error())
		return err
	}
	a.mu.Lock()
	a.cachePutLocked(idx, copyData)
	a.stats.Writes++
	a.stats.SyncedWrites++
	a.stats.BytesWritten += int64(len(copyData))
	a.mu.Unlock()
	a.setLastError("")
	return nil
}

func (a *Agent) writeRemote(ctx context.Context, idx int64, data []byte) error {
	sess, err := a.ensureSession(ctx)
	if err != nil {
		return err
	}
	remounted := false
	retries := 0
	for {
		path := fmt.Sprintf("/api/session/%s/chunk/%d", url.PathEscape(sess.ID), idx)
		status, body, err := a.request(ctx, http.MethodPost, path, data, "application/octet-stream")
		if err == nil && (status == http.StatusOK || status == http.StatusNoContent) {
			a.mu.Lock()
			a.stats.BytesWritten += int64(len(data))
			a.mu.Unlock()
			return nil
		}
		if err == nil && status == http.StatusNotFound {
			if remounted {
				return clientErr(http.StatusBadGateway, "会话不存在（已重挂仍失败）: %s", upstreamMessage(body))
			}
			ns, rerr := a.remount(ctx, sess.ID)
			if rerr != nil {
				return rerr
			}
			sess = ns
			remounted = true
			continue
		}
		if err == nil && status == http.StatusForbidden {
			return clientErr(http.StatusForbidden, "无盘写入被拒绝: %s", upstreamMessage(body))
		}
		if err == nil && status == http.StatusBadRequest {
			return clientErr(http.StatusBadRequest, "无盘写入被拒绝: %s", upstreamMessage(body))
		}
		if err != nil || status >= 500 {
			if retries < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
				retries++
				continue
			}
			if err != nil {
				return clientErr(http.StatusServiceUnavailable, "无盘写入失败（disklessd 不可达）: %v", err)
			}
			return clientErr(http.StatusBadGateway, "无盘写入失败（HTTP %d）: %s", status, upstreamMessage(body))
		}
		return clientErr(http.StatusBadGateway, "无盘写入失败（HTTP %d）: %s", status, upstreamMessage(body))
	}
}

// Flush writes all pending chunks to disklessd and returns how many were flushed.
func (a *Agent) Flush(ctx context.Context) (int, error) {
	a.flushMu.Lock()
	defer a.flushMu.Unlock()
	return a.flushPending(ctx)
}

func (a *Agent) flushPending(ctx context.Context) (int, error) {
	a.mu.Lock()
	if len(a.pending) == 0 {
		a.mu.Unlock()
		return 0, nil
	}
	entries := make(map[int64][]byte, len(a.pending))
	keys := make([]int64, 0, len(a.pending))
	for idx, data := range a.pending {
		entries[idx] = data
		keys = append(keys, idx)
	}
	a.mu.Unlock()
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	if _, err := a.ensureSession(ctx); err != nil {
		a.mu.Lock()
		a.stats.FlushErrors++
		a.mu.Unlock()
		a.setLastError(err.Error())
		return 0, err
	}
	flushed := 0
	var firstErr error
	for _, idx := range keys {
		data := entries[idx]
		if err := a.writeRemote(ctx, idx, data); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		a.mu.Lock()
		if cur, ok := a.pending[idx]; ok && bytes.Equal(cur, data) {
			delete(a.pending, idx)
			flushed++
		}
		a.stats.FlushedChunks++
		a.mu.Unlock()
	}
	if firstErr != nil {
		a.mu.Lock()
		a.stats.FlushErrors++
		a.mu.Unlock()
		a.setLastError(firstErr.Error())
		return flushed, firstErr
	}
	a.setLastError("")
	return flushed, nil
}

// Reset clears the session's diff blocks on disklessd and drops local cache/pending.
func (a *Agent) Reset(ctx context.Context) error {
	a.flushMu.Lock()
	defer a.flushMu.Unlock()
	sess, err := a.ensureSession(ctx)
	if err != nil {
		return err
	}
	remounted := false
	retries := 0
	for {
		status, body, err := a.request(ctx, http.MethodPost, "/api/session/"+url.PathEscape(sess.ID)+"/reset", nil, "")
		if err == nil && status == http.StatusOK {
			a.mu.Lock()
			a.pending = map[int64][]byte{}
			a.clearCacheLocked()
			a.stats.Resets++
			a.mu.Unlock()
			a.setLastError("")
			return nil
		}
		if err == nil && status == http.StatusNotFound {
			if remounted {
				return clientErr(http.StatusBadGateway, "会话不存在（重挂后还原仍失败）: %s", upstreamMessage(body))
			}
			ns, rerr := a.remount(ctx, sess.ID)
			if rerr != nil {
				return rerr
			}
			sess = ns
			remounted = true
			continue
		}
		if err == nil && status == http.StatusForbidden {
			return clientErr(http.StatusForbidden, "无盘还原被拒绝: %s", upstreamMessage(body))
		}
		if err != nil || status >= 500 {
			if retries < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
				retries++
				continue
			}
			if err != nil {
				return clientErr(http.StatusServiceUnavailable, "无盘还原失败（disklessd 不可达）: %v", err)
			}
			return clientErr(http.StatusBadGateway, "无盘还原失败（HTTP %d）: %s", status, upstreamMessage(body))
		}
		return clientErr(http.StatusBadGateway, "无盘还原失败（HTTP %d）: %s", status, upstreamMessage(body))
	}
}

// Unmount flushes pending writes and deletes the session on disklessd.
func (a *Agent) Unmount(ctx context.Context) error {
	a.flushMu.Lock()
	defer a.flushMu.Unlock()
	if _, err := a.flushPending(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	sess := a.session
	a.mu.Unlock()
	if sess == nil {
		a.mu.Lock()
		a.pending = map[int64][]byte{}
		a.clearCacheLocked()
		a.mu.Unlock()
		return nil
	}
	retries := 0
	for {
		status, body, err := a.request(ctx, http.MethodDelete, "/api/session/"+url.PathEscape(sess.ID), nil, "")
		if err == nil && (status == http.StatusOK || status == http.StatusNotFound) {
			a.mu.Lock()
			if a.session != nil && a.session.ID == sess.ID {
				a.session = nil
			}
			a.pending = map[int64][]byte{}
			a.clearCacheLocked()
			a.stats.Unmounts++
			a.mu.Unlock()
			a.setLastError("")
			return nil
		}
		if err == nil && status == http.StatusForbidden {
			return clientErr(http.StatusForbidden, "无盘解除挂载被拒绝: %s", upstreamMessage(body))
		}
		if err != nil || status >= 500 {
			if retries < a.cfg.RetryCount && sleepCtx(ctx, a.cfg.RetryInterval) {
				retries++
				continue
			}
			if err != nil {
				return clientErr(http.StatusServiceUnavailable, "无盘解除挂载失败（disklessd 不可达）: %v", err)
			}
			return clientErr(http.StatusBadGateway, "无盘解除挂载失败（HTTP %d）: %s", status, upstreamMessage(body))
		}
		return clientErr(http.StatusBadGateway, "无盘解除挂载失败（HTTP %d）: %s", status, upstreamMessage(body))
	}
}

// request performs one upstream HTTP call; non-2xx statuses are returned to callers.
func (a *Agent) request(ctx context.Context, method, path string, body []byte, contentType string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.Diskless+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, data, nil
}

func upstreamMessage(body []byte) string {
	var out struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &out) == nil && out.Error != "" {
		return out.Error
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		return "空响应"
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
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

func (a *Agent) setLastError(msg string) {
	a.mu.Lock()
	if msg == "" || a.lastError != msg {
		a.lastError = msg
	}
	a.mu.Unlock()
}

func (a *Agent) cacheGetLocked(idx int64) ([]byte, bool) {
	el, ok := a.cache[idx]
	if !ok {
		return nil, false
	}
	a.cacheOrder.MoveToFront(el)
	return el.Value.(*cacheEntry).data, true
}

func (a *Agent) cachePutLocked(idx int64, data []byte) {
	if a.cacheMax <= 0 || int64(len(data)) > a.cacheMax {
		return
	}
	if el, ok := a.cache[idx]; ok {
		entry := el.Value.(*cacheEntry)
		a.cacheBytes += int64(len(data) - len(entry.data))
		entry.data = data
		a.cacheOrder.MoveToFront(el)
	} else {
		el := a.cacheOrder.PushFront(&cacheEntry{idx: idx, data: data})
		a.cache[idx] = el
		a.cacheBytes += int64(len(data))
	}
	for a.cacheBytes > a.cacheMax && a.cacheOrder.Len() > 0 {
		back := a.cacheOrder.Back()
		entry := back.Value.(*cacheEntry)
		a.cacheOrder.Remove(back)
		delete(a.cache, entry.idx)
		a.cacheBytes -= int64(len(entry.data))
	}
}

func (a *Agent) clearCacheLocked() {
	a.cache = map[int64]*list.Element{}
	a.cacheOrder = list.New()
	a.cacheBytes = 0
}
