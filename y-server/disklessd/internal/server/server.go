// Package server 实现 disklessd 的存储与 HTTP API。
//
// 存储模型（真实可用的最小无盘服务端）：
//   - 母盘（base image）：data/images/<name>.img 原始镜像文件，只读共享。
//     按固定分块（默认 4MB）被顾客机按需读取。
//   - 会话（session）：每台顾客机一个 data/sessions/<sid>/ 目录，
//     meta.json 记录机位/母盘/脏块清单，<idx>.bin 是该机位写过的差分块。
//     读请求优先命中差分块，未命中回落母盘——即"母盘只读 + 每机差分回写"。
//   - 秒级还原：清空某会话的差分块即可，母盘不动。
//
// 挂载会话前先反向调用 portal-ui /api/diskless/auth?machine_id= 校验机位授权，
// 未授权（或 portal 不可达且开了严格模式）则拒绝，与原 C++ 骨架约定一致。
package server

import (
	"container/list"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"netbar-common/httpclient"
	"netbar-common/httpx"
)

const (
	defaultChunk     = int64(4) << 20 // 4MB
	dirPerm          = 0o755
	chunkCacheBudget = int64(256) << 20 // 块缓存上限 256MB（热点块避免反复整块读盘）
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Session 是一台顾客机的差分回写盘。
type Session struct {
	ID         string    `json:"id"`
	MachineID  string    `json:"machine_id"`
	Image      string    `json:"image"`
	ImageSize  int64     `json:"image_size"`
	ChunkSize  int64     `json:"chunk_size"`
	CreatedAt  time.Time `json:"created_at"`
	Group      string    `json:"group,omitempty"`
	DirtyBytes int64     `json:"-"`

	mu    sync.Mutex
	ioMu  sync.Mutex
	dirty map[int64]bool
}

// Server 持有母盘/会话存储目录与配置。
type Server struct {
	dataDir    string
	portal     string
	strictAuth bool
	chunk      int64
	startedAt  time.Time
	client     *http.Client
	version    string

	iscsiAddr string
	iscsiIQN  string
	pxeAddr   string
	tftpAddr  string
	bootHTTP  string

	mu            sync.Mutex
	sessions      map[string]*Session
	machineImages map[string]string // 单配置下的机位→母盘映射（可选）

	chunkCacheMu    sync.Mutex
	chunkCache      map[string]*list.Element
	chunkCacheOrder *list.List
	chunkCacheBytes int64
}

// chunkCacheEntry 是缓存中的一个块（key 形如 "b:<image>:<idx>" / "o:<sid>:<idx>"）。
type chunkCacheEntry struct {
	key  string
	data []byte
}

func (s *Server) chunkCacheGet(key string) ([]byte, bool) {
	s.chunkCacheMu.Lock()
	defer s.chunkCacheMu.Unlock()
	if el, ok := s.chunkCache[key]; ok {
		s.chunkCacheOrder.MoveToFront(el)
		return el.Value.(*chunkCacheEntry).data, true
	}
	return nil, false
}

func (s *Server) chunkCachePut(key string, data []byte) {
	s.chunkCacheMu.Lock()
	defer s.chunkCacheMu.Unlock()
	if s.chunkCache == nil {
		return
	}
	if el, ok := s.chunkCache[key]; ok {
		ent := el.Value.(*chunkCacheEntry)
		s.chunkCacheBytes += int64(len(data)) - int64(len(ent.data))
		ent.data = data
		s.chunkCacheOrder.MoveToFront(el)
	} else {
		el := s.chunkCacheOrder.PushFront(&chunkCacheEntry{key: key, data: data})
		s.chunkCache[key] = el
		s.chunkCacheBytes += int64(len(data))
	}
	for s.chunkCacheBytes > chunkCacheBudget && s.chunkCacheOrder.Len() > 0 {
		back := s.chunkCacheOrder.Back()
		ent := back.Value.(*chunkCacheEntry)
		s.chunkCacheOrder.Remove(back)
		delete(s.chunkCache, ent.key)
		s.chunkCacheBytes -= int64(len(ent.data))
	}
}

// chunkCacheClear 清除指定前缀的缓存项（如 "o:<sid>:" 或 "b:<image>:"）。
func (s *Server) chunkCacheClear(prefix string) {
	s.chunkCacheMu.Lock()
	defer s.chunkCacheMu.Unlock()
	for key, el := range s.chunkCache {
		if strings.HasPrefix(key, prefix) {
			s.chunkCacheBytes -= int64(len(el.Value.(*chunkCacheEntry).data))
			s.chunkCacheOrder.Remove(el)
			delete(s.chunkCache, key)
		}
	}
}

func (s *Server) logf(format string, args ...any) {
	log.Printf(format, args...)
}

// SetMachineImages 设置机位到母盘的默认映射（单配置文件内指定，避免多实例）。
func (s *Server) SetMachineImages(m map[string]string) {
	s.mu.Lock()
	s.machineImages = m
	s.mu.Unlock()
}

// SetProtocolInfo stores the iSCSI/boot endpoint summary reported by /health
// and /api/status (purely informational).
func (s *Server) SetProtocolInfo(iscsiAddr, iscsiIQN, pxeAddr, tftpAddr, bootHTTP string) {
	s.mu.Lock()
	s.iscsiAddr, s.iscsiIQN = iscsiAddr, iscsiIQN
	s.pxeAddr, s.tftpAddr, s.bootHTTP = pxeAddr, tftpAddr, bootHTTP
	s.mu.Unlock()
}

// New 创建 Server 并从磁盘恢复既有会话（重启不丢机位状态）。
func New(dataDir, portal string, strictAuth bool, chunkMB int64) (*Server, error) {
	if chunkMB <= 0 {
		chunkMB = defaultChunk >> 20
	}
	s := &Server{
		dataDir:         dataDir,
		portal:          portal,
		strictAuth:      strictAuth,
		chunk:           chunkMB << 20,
		startedAt:       time.Now(),
		client:          httpclient.NoProxy(5 * time.Second),
		sessions:        map[string]*Session{},
		chunkCache:      map[string]*list.Element{},
		chunkCacheOrder: list.New(),
	}
	for _, dir := range []string{filepath.Join(dataDir, "images"), filepath.Join(dataDir, "sessions")} {
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return nil, err
		}
	}
	return s, s.loadSessions()
}

// SetVersion sets the version reported on /health.
func (s *Server) SetVersion(v string) {
	s.mu.Lock()
	s.version = v
	s.mu.Unlock()
}

// loadSessions 扫描 sessions 目录，重建内存索引。
func (s *Server) loadSessions() error {
	entries, err := os.ReadDir(s.sessionDir())
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sess, err := s.readMeta(filepath.Join(s.sessionDir(), e.Name()))
		if err != nil {
			continue // 损坏的会话目录跳过，不影响其他机位
		}
		sess.dirty = map[int64]bool{}
		for _, f := range mustReadDir(filepath.Join(s.sessionDir(), e.Name())) {
			if idx, ok := parseChunkName(f.Name()); ok {
				sess.dirty[idx] = true
				if fi, err := f.Info(); err == nil {
					sess.DirtyBytes += fi.Size()
				}
			}
		}
		s.sessions[sess.ID] = sess
	}
	return nil
}

// ---- 路径助手 ----

func (s *Server) imageDir() string   { return filepath.Join(s.dataDir, "images") }
func (s *Server) sessionDir() string { return filepath.Join(s.dataDir, "sessions") }
func (s *Server) imagePath(name string) string {
	return filepath.Join(s.imageDir(), name+".img")
}
func (s *Server) sessionPath(sid string) string {
	return filepath.Join(s.sessionDir(), sid)
}

func mustReadDir(dir string) []os.DirEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	return entries
}

func parseChunkName(name string) (int64, bool) {
	idx, err := strconv.ParseInt(strings.TrimSuffix(name, ".bin"), 10, 64)
	return idx, err == nil && idx >= 0
}

func sanitizeName(name string) bool { return nameRe.MatchString(name) }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- 母盘管理 ----

// ListImages 返回全部母盘（名称、大小、分块数）。
func (s *Server) ListImages() []map[string]any {
	out := []map[string]any{}
	entries, _ := os.ReadDir(s.imageDir())
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".img") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":       strings.TrimSuffix(e.Name(), ".img"),
			"size":       fi.Size(),
			"chunks":     (fi.Size() + s.chunk - 1) / s.chunk,
			"chunk_size": s.chunk,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["name"].(string) < out[j]["name"].(string)
	})
	return out
}

// CreateImage 建一张指定大小的空白母盘（稀疏文件，秒级完成）。
func (s *Server) CreateImage(name string, sizeGB int64) error {
	if !sanitizeName(name) {
		return fmt.Errorf("镜像名只允许字母数字下划线中划线")
	}
	if sizeGB <= 0 || sizeGB > 4096 {
		return fmt.Errorf("size_gb 需在 1..4096")
	}
	path := s.imagePath(name)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("镜像 %s 已存在", name)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Truncate(sizeGB << 30)
}

// ImportImage 从本机已有文件复制为母盘。
func (s *Server) ImportImage(name, source string) error {
	if !sanitizeName(name) {
		return fmt.Errorf("镜像名只允许字母数字下划线中划线")
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(s.imagePath(name), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer dst.Close()
	_, err = io.Copy(dst, src)
	if err == nil {
		s.chunkCacheClear(fmt.Sprintf("b:%s:", name))
	}
	return err
}

// DeleteImage 删除母盘；有机位在使用时拒绝。
func (s *Server) DeleteImage(name string) error {
	s.mu.Lock()
	for _, sess := range s.sessions {
		if sess.Image == name {
			s.mu.Unlock()
			return fmt.Errorf("镜像 %s 正在被机位 %s 使用", name, sess.MachineID)
		}
	}
	s.mu.Unlock()
	s.chunkCacheClear(fmt.Sprintf("b:%s:", name))
	return os.Remove(s.imagePath(name))
}

// ---- 会话（机位挂载 / 差分回写 / 秒级还原）----

type portalAuth struct {
	OK         bool   `json:"ok"`
	Authorized bool   `json:"authorized"`
	MachineID  string `json:"machine_id"`
	DiskImage  string `json:"disk_image"`
	Group      *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		DiskImage string `json:"disk_image"`
	} `json:"group"`
}

// checkAuth 反向调用 portal-ui 校验机位授权。
func (s *Server) checkAuth(machineID string) (*portalAuth, error) {
	resp, err := s.client.Post(s.portal+"/api/diskless/auth?machine_id="+machineID, "application/x-www-form-urlencoded", nil)
	if err != nil {
		if s.strictAuth {
			return nil, fmt.Errorf("portal 不可达且为严格授权模式: %w", err)
		}
		return &portalAuth{OK: true, Authorized: true, MachineID: machineID}, nil
	}
	defer resp.Body.Close()
	var out portalAuth
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		if s.strictAuth {
			return nil, fmt.Errorf("授权响应解析失败: %w", err)
		}
		return &portalAuth{OK: true, Authorized: true, MachineID: machineID}, nil
	}
	return &out, nil
}

// MountSession 为机位挂载会话：授权校验 → 选母盘 → 建/复用会话。
func (s *Server) MountSession(machineID, image string) (*Session, error) {
	if machineID == "" {
		return nil, fmt.Errorf("machine_id 必填")
	}
	auth, err := s.checkAuth(machineID)
	if err != nil {
		return nil, err
	}
	if !auth.Authorized {
		return nil, fmt.Errorf("机位 %s 未授权", machineID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if image == "" {
		image = auth.DiskImage // 顾客机分组指定的镜像优先
	}
	if image == "" {
		// 单配置：iSCSI 登录未带镜像时，按配置文件中的机位→母盘映射选择。
		image = s.machineImages[machineID]
	}
	if image == "" {
		// 单配置多机位：未指定默认母盘时，复用该机位已有会话绑定的母盘。
		for _, sess := range s.sessions {
			if sess.MachineID == machineID {
				image = sess.Image
				break
			}
		}
	}
	if image == "" {
		imgs := s.ListImages()
		if len(imgs) == 0 {
			return nil, fmt.Errorf("尚无母盘，请先 POST /api/images 导入")
		}
		image = imgs[0]["name"].(string)
	}
	if !sanitizeName(image) {
		return nil, fmt.Errorf("镜像名非法")
	}
	fi, err := os.Stat(s.imagePath(image))
	if err != nil {
		return nil, fmt.Errorf("母盘 %s 不存在", image)
	}

	// 同一机位复用既有会话。
	for _, sess := range s.sessions {
		if sess.MachineID == machineID && sess.Image == image {
			return sess, nil
		}
	}
	group := ""
	if auth.Group != nil {
		group = auth.Group.Name
	}
	sess := &Session{
		ID:        newID(),
		MachineID: machineID,
		Image:     image,
		ImageSize: fi.Size(),
		ChunkSize: s.chunk,
		CreatedAt: time.Now(),
		Group:     group,
		dirty:     map[int64]bool{},
	}
	dir := s.sessionPath(sess.ID)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, err
	}
	if err := s.writeMeta(sess); err != nil {
		return nil, err
	}
	s.sessions[sess.ID] = sess
	return sess, nil
}

// writeMeta 持久化会话元数据（含脏块清单）。
func (s *Server) writeMeta(sess *Session) error {
	sess.mu.Lock()
	idxs := make([]int64, 0, len(sess.dirty))
	for idx := range sess.dirty {
		idxs = append(idxs, idx)
	}
	sess.mu.Unlock()
	sort.Slice(idxs, func(i, j int) bool { return idxs[i] < idxs[j] })
	out := map[string]any{
		"id": sess.ID, "machine_id": sess.MachineID, "image": sess.Image,
		"image_size": sess.ImageSize, "chunk_size": sess.ChunkSize,
		"created_at": sess.CreatedAt.Format(time.RFC3339), "group": sess.Group,
		"dirty_chunks": idxs,
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return os.WriteFile(filepath.Join(s.sessionPath(sess.ID), "meta.json"), b, 0o644)
}

// readMeta 读取会话元数据。
func (s *Server) readMeta(dir string) (*Session, error) {
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil, err
	}
	var m struct {
		ID        string `json:"id"`
		MachineID string `json:"machine_id"`
		Image     string `json:"image"`
		ImageSize int64  `json:"image_size"`
		ChunkSize int64  `json:"chunk_size"`
		CreatedAt string `json:"created_at"`
		Group     string `json:"group"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.ID == "" || m.MachineID == "" {
		return nil, fmt.Errorf("meta 不完整")
	}
	created, _ := time.Parse(time.RFC3339, m.CreatedAt)
	return &Session{ID: m.ID, MachineID: m.MachineID, Image: m.Image,
		ImageSize: m.ImageSize, ChunkSize: m.ChunkSize, CreatedAt: created, Group: m.Group,
		dirty: map[int64]bool{}}, nil
}

// ReadChunk 读一个块：会话读优先差分块，未命中回落母盘。
func (s *Server) ReadChunk(sid string, idx int64, overlay bool) ([]byte, error) {
	s.mu.Lock()
	sess, ok := s.sessions[sid]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("会话不存在")
	}
	sess.mu.Lock()
	dirty := sess.dirty[idx]
	sess.mu.Unlock()
	if overlay && dirty {
		key := fmt.Sprintf("o:%s:%d", sid, idx)
		if b, hit := s.chunkCacheGet(key); hit {
			return b, nil
		}
		b, err := os.ReadFile(filepath.Join(s.sessionPath(sid), fmt.Sprintf("%d.bin", idx)))
		if err == nil {
			s.chunkCachePut(key, b)
			return b, nil
		}
	}
	return s.readBaseChunk(sess.Image, idx)
}

// readBaseChunk 从母盘读块（越界补零到整块长度）。
func (s *Server) readBaseChunk(image string, idx int64) ([]byte, error) {
	key := fmt.Sprintf("b:%s:%d", image, idx)
	if b, hit := s.chunkCacheGet(key); hit {
		return b, nil
	}
	f, err := os.Open(s.imagePath(image))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, s.chunk)
	n, err := f.ReadAt(buf, idx*s.chunk)
	if err != nil && err != io.EOF {
		return nil, err
	}
	out := buf[:n]
	s.chunkCachePut(key, out)
	return out, nil
}

// WriteChunk 把顾客机写回的块落为差分块。
func (s *Server) WriteChunk(sid string, idx int64, data []byte) error {
	s.mu.Lock()
	sess, ok := s.sessions[sid]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	if idx < 0 || idx*s.chunk >= sess.ImageSize {
		return fmt.Errorf("块号越界")
	}
	if err := os.WriteFile(filepath.Join(s.sessionPath(sid), fmt.Sprintf("%d.bin", idx)), data, 0o644); err != nil {
		return err
	}
	s.chunkCachePut(fmt.Sprintf("o:%s:%d", sid, idx), data)
	sess.mu.Lock()
	added := !sess.dirty[idx]
	if added {
		sess.dirty[idx] = true
		sess.DirtyBytes += int64(len(data))
	}
	sess.mu.Unlock()
	// 仅当脏块清单变化时才重写 meta.json；同块反复写不重复落盘，避免写放大。
	if !added {
		return nil
	}
	return s.writeMeta(sess)
}

// ResetSession 秒级还原：清空差分块，母盘不动。
func (s *Server) ResetSession(sid string) error {
	s.mu.Lock()
	sess, ok := s.sessions[sid]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	dir := s.sessionPath(sid)
	for _, f := range mustReadDir(dir) {
		if _, ok := parseChunkName(f.Name()); ok {
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
				return err
			}
		}
	}
	sess.mu.Lock()
	sess.dirty = map[int64]bool{}
	sess.DirtyBytes = 0
	sess.mu.Unlock()
	s.chunkCacheClear(fmt.Sprintf("o:%s:", sid))
	return s.writeMeta(sess)
}

// DropSession 解除机位挂载并删除会话。
func (s *Server) DropSession(sid string) error {
	s.mu.Lock()
	_, ok := s.sessions[sid]
	delete(s.sessions, sid)
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	s.chunkCacheClear(fmt.Sprintf("o:%s:", sid))
	return os.RemoveAll(s.sessionPath(sid))
}

// ListSessions 返回会话概要。
func (s *Server) ListSessions() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]map[string]any, 0, len(s.sessions))
	for _, sess := range s.sessions {
		sess.mu.Lock()
		dirty := len(sess.dirty)
		bytes := sess.DirtyBytes
		sess.mu.Unlock()
		out = append(out, map[string]any{
			"id": sess.ID, "machine_id": sess.MachineID, "image": sess.Image,
			"group": sess.Group, "created_at": sess.CreatedAt.Format(time.RFC3339),
			"dirty_chunks": dirty, "written_bytes": bytes,
			"chunk_size": sess.ChunkSize, "image_size": sess.ImageSize,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["machine_id"].(string) < out[j]["machine_id"].(string)
	})
	return out
}

// ---- HTTP 处理器 ----

// Register 把全部 API 挂到 mux 上。
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		n := len(s.sessions)
		ver := s.version
		iAddr, iIQN := s.iscsiAddr, s.iscsiIQN
		pAddr, tAddr, bHTTP := s.pxeAddr, s.tftpAddr, s.bootHTTP
		s.mu.Unlock()
		httpx.WriteJSON(w, 200, map[string]any{
			"ok": true, "module": "disklessd", "service": "disklessd", "version": ver, "uptime_s": int(time.Since(s.startedAt).Seconds()),
			"images": len(s.ListImages()), "sessions": n, "chunk_size": s.chunk,
			"iscsi": map[string]any{"enabled": iAddr != "", "addr": iAddr, "iqn": iIQN},
			"boot":  map[string]any{"pxe_addr": pAddr, "tftp_addr": tAddr, "http": bHTTP},
		})
	})

	mux.HandleFunc("GET /api/images", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"images": s.ListImages()})
	})
	mux.HandleFunc("POST /api/images", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name   string `json:"name"`
			SizeGB int64  `json:"size_gb"`
			Source string `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": "bad json"})
			return
		}
		var err error
		if in.Source != "" {
			err = s.ImportImage(in.Name, in.Source)
		} else {
			err = s.CreateImage(in.Name, in.SizeGB)
		}
		if err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "name": in.Name})
	})
	mux.HandleFunc("DELETE /api/images/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DeleteImage(r.PathValue("name")); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// 母盘只读直读（更新代理/超级客户端用）。
	mux.HandleFunc("GET /api/image/{name}/chunk/{idx}", func(w http.ResponseWriter, r *http.Request) {
		s.serveChunk(w, r.PathValue("idx"), "", false)
	})

	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"sessions": s.ListSessions()})
	})
	mux.HandleFunc("POST /api/session", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			MachineID string `json:"machine_id"`
			Image     string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": "bad json"})
			return
		}
		sess, err := s.MountSession(in.MachineID, in.Image)
		if err != nil {
			httpx.WriteJSON(w, 403, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{
			"ok": true, "session": sess, "chunk_size": sess.ChunkSize,
		})
	})
	mux.HandleFunc("GET /api/session/{sid}/chunk/{idx}", func(w http.ResponseWriter, r *http.Request) {
		s.serveChunk(w, r.PathValue("idx"), r.PathValue("sid"), true)
	})
	mux.HandleFunc("POST /api/session/{sid}/chunk/{idx}", func(w http.ResponseWriter, r *http.Request) {
		idx, err := strconv.ParseInt(r.PathValue("idx"), 10, 64)
		if err != nil || idx < 0 {
			httpx.WriteJSON(w, 400, map[string]any{"error": "bad idx"})
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.chunk))
		if err != nil || len(data) == 0 {
			httpx.WriteJSON(w, 400, map[string]any{"error": "bad body"})
			return
		}
		if err := s.WriteChunk(r.PathValue("sid"), idx, data); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "idx": idx})
	})
	mux.HandleFunc("POST /api/session/{sid}/reset", func(w http.ResponseWriter, r *http.Request) {
		if err := s.ResetSession(r.PathValue("sid")); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "reset": r.PathValue("sid")})
	})
	mux.HandleFunc("DELETE /api/session/{sid}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DropSession(r.PathValue("sid")); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		n := len(s.sessions)
		iAddr, iIQN := s.iscsiAddr, s.iscsiIQN
		pAddr, tAddr, bHTTP := s.pxeAddr, s.tftpAddr, s.bootHTTP
		s.mu.Unlock()
		httpx.WriteJSON(w, 200, map[string]any{
			"service": "disklessd", "uptime_s": int(time.Since(s.startedAt).Seconds()),
			"chunk_size": s.chunk, "images": s.ListImages(), "sessions": s.ListSessions(),
			"session_count": n, "generated_at": time.Now().Format(time.RFC3339),
			"iscsi": map[string]any{"enabled": iAddr != "", "addr": iAddr, "iqn": iIQN},
			"boot":  map[string]any{"pxe_addr": pAddr, "tftp_addr": tAddr, "http": bHTTP},
		})
	})
}

// serveChunk 输出块内容（application/octet-stream）。
func (s *Server) serveChunk(w http.ResponseWriter, idxStr, sid string, overlay bool) {
	idx, err := strconv.ParseInt(idxStr, 10, 64)
	if err != nil || idx < 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "bad idx"})
		return
	}
	data, err := s.ReadChunk(sid, idx, overlay)
	if err != nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
