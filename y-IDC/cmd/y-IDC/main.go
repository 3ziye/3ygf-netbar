// idcd is the IDC server: a Go + MySQL backend with a Node.js frontend, providing resource upload, management, and manifest delivery.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"netbar-common/config"
	"netbar-common/httpx"
	"netbar-common/update"
	idcver "y-IDC"
	"y-IDC/internal/auth"
	"y-IDC/internal/store"
	"y-IDC/protocol"
	webdist "y-IDC/web"
)

var st *store.Store
var dataDir string

var (
	adminUser     string
	adminPass     string
	serverSecrets map[string]string // serverID -> secret (server login pre-shared key)
	demoMode      bool              // 未配置 server-secrets 时是否放行任意非空 secret（仅本地演示）
	webRoot       = mustWebRoot()   // 内嵌前端构建产物 web/dist
)

// mustWebRoot 取内嵌前端的 dist 子目录（编译期已校验 dist 存在）。
func mustWebRoot() fs.FS {
	sub, err := fs.Sub(webdist.Dist, "dist")
	if err != nil {
		panic("内嵌前端缺失（先 cd web && npm run build 再编译 idcd）: " + err.Error())
	}
	return sub
}

type idcConfig struct {
	Addr          string `json:"addr"`
	Data          string `json:"data"`
	DB            string `json:"db"`
	DSN           string `json:"dsn"`
	AdminUser     string `json:"admin-user"`
	AdminPass     string `json:"admin-pass"`
	ServerSecrets string `json:"server-secrets"`
	Demo          bool   `json:"demo"`
	WechatAppID   string `json:"wechat-appid"`
	WechatSecret  string `json:"wechat-secret"`
	MobileDemo    bool   `json:"mobile-demo"`
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 y-IDC.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg idcConfig
	if err := config.Defaults("y-IDC", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("y-IDC", *configPath, "y-IDC.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "y-IDC.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if os.Getenv("NETBAR_DATA_DIR") != "" && os.Getenv("NETBAR_DB_PATH") == "" {
		cfg.DB = filepath.Join(cfg.Data, "idcd.db")
	}
	dataDir, adminUser, adminPass, demoMode = cfg.Data, cfg.AdminUser, cfg.AdminPass, cfg.Demo
	if adminPass == "admin123" {
		log.Printf("[警告] 管理后台仍在使用默认口令 admin123，生产环境请修改 y-IDC.json 的 admin-pass（或 NETBAR_ADMIN_PASS）")
	}

	serverSecrets = map[string]string{}
	for _, pair := range strings.Split(cfg.ServerSecrets, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), ":", 2)
		if len(parts) == 2 && parts[0] != "" {
			serverSecrets[parts[0]] = parts[1]
		}
	}

	var err error
	st, err = store.Open(cfg.Data, cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开资源仓库失败: %v", err)
	}
	defer st.Close()
	if err := st.EnsureCodes(); err != nil {
		log.Fatalf("补齐资源编号失败: %v", err)
	}
	if err := st.EnsureDefaultMenu(); err != nil {
		log.Printf("初始化默认菜单失败（不影响启动）: %v", err)
	}
	// 游戏大全的二级菜单必须与已导入的资源分类一一对应（含后续新抓取的分类）。
	if err := st.EnsureMenuCategories(); err != nil {
		log.Printf("同步分类菜单失败（不影响启动）: %v", err)
	}

	mux := http.NewServeMux()
	// 桌面端签名更新通道：<data>/desktop-updates/<channel>/manifest.json 与 files/。
	// 可用 NETBAR_DESKTOP_UPDATES_DIR 覆盖发布目录；未发布清单时返回 404，不影响其它接口。
	desktopUpdatesDir := os.Getenv("NETBAR_DESKTOP_UPDATES_DIR")
	if desktopUpdatesDir == "" {
		desktopUpdatesDir = filepath.Join(cfg.Data, "desktop-updates")
	}
	update.Register(mux, desktopUpdatesDir)
	httpx.RegisterMetrics(mux, "idc", idcver.Version)
	mux.HandleFunc("GET /health", httpx.Health("idc", idcver.Version, map[string]any{
		"role": "idc", "store": st.Mode(),
	}))
	mux.HandleFunc("GET /api/manifest", handleManifest)
	mux.HandleFunc("POST /api/resources", withAdmin(handleUpload))
	mux.HandleFunc("GET /api/resources", handleList)
	mux.HandleFunc("GET /api/resources/by-code", handleResourcesByCode)
	mux.HandleFunc("GET /api/resources/code-audits", withAdmin(handleCodeAudits))
	mux.HandleFunc("POST /api/resources/bulk-import", withAdmin(handleBulkImport))
	mux.HandleFunc("DELETE /api/resources/{id}", withAdmin(handleDelete))
	mux.HandleFunc("PATCH /api/resources/{id}", withAdmin(handleUpdateMeta))
	mux.HandleFunc("POST /api/rank", withAdmin(handleSyncRank)) // Leaderboard sync: bulk-update hot score/sales by code
	mux.HandleFunc("GET /api/files/{id}", handleFile)
	mux.HandleFunc("GET /api/config/{name}", handleGetConfig)
	mux.HandleFunc("PUT /api/config/{name}", handleSetConfig)
	mux.HandleFunc("POST /api/config/{name}", handleSetConfig)
	mux.HandleFunc("GET /api/config", handleListConfigs)

	// ===== Menu tree: top-level menus (group/game list/web) + submenus =====
	mux.HandleFunc("GET /api/menu", handleGetMenu)
	mux.HandleFunc("POST /api/menu", withAdmin(handleSaveMenu))
	mux.HandleFunc("DELETE /api/menu/{id}", withAdmin(handleDeleteMenu))

	// ===== Login & auth =====
	mux.HandleFunc("POST /api/login", handleLogin)
	mux.HandleFunc("POST /api/logout", withAdmin(handleLogout))
	mux.HandleFunc("GET /api/me", withAdmin(handleMe))
	// ===== Config as resources (each top-level menu is a JSON resource) =====
	mux.HandleFunc("GET /api/config-resources", handleListConfigResources)
	// ===== Patches (zip packages + scheduled activation) =====
	mux.HandleFunc("GET /api/patches", handleListPatches)
	mux.HandleFunc("GET /api/patches/config", handlePatchConfig) // Fetched by the client downloader
	mux.HandleFunc("POST /api/patches", withAdmin(handleSavePatch))
	mux.HandleFunc("DELETE /api/patches/{id}", withAdmin(handleDeletePatch))
	// ===== Special resources: update packages for client / server / cashier =====
	mux.HandleFunc("GET /api/packages", handleListPackages)
	mux.HandleFunc("POST /api/packages", withAdmin(handleSavePackage))
	mux.HandleFunc("DELETE /api/packages/{id}", withAdmin(handleDeletePackage))
	mux.HandleFunc("POST /api/server/updates", handleServerUpdates)
	mux.HandleFunc("GET /api/server-updates", withAdmin(handleListServerUpdates))
	// ===== Server login (HMAC, in auth package) & client machine state sync =====
	mux.HandleFunc("GET /api/servers", handleListServers)
	mux.HandleFunc("GET /api/servers/{id}", handleGetServer)
	mux.HandleFunc("POST /api/server/machines", handleServerReport)
	// ===== Server layer3: game package manifest + update progress report/query =====
	mux.HandleFunc("GET /api/game-packages/config", handleGamePackageConfig)
	mux.HandleFunc("POST /api/server/game-progress", handleGameProgressReport)
	mux.HandleFunc("GET /api/server/game-progress", withAdmin(handleListGameProgress))
	mux.HandleFunc("GET /api/game-progress/{serverID}", withAdmin(handleListGameProgress))
	// ===== Server layer3 P2P relay (IDC is the relay server between store nodes) =====
	mux.HandleFunc("POST /api/server/relay/announce", handleRelayAnnounce)
	mux.HandleFunc("GET /api/server/relay/peers", handleRelayPeers)
	mux.HandleFunc("GET /api/server/relay/piece/{gameID}/{idx}", handleRelayPiece)
	mux.HandleFunc("GET /api/server/relay/status", handleRelayStatus)
	// ===== Licensing (merged from the license service): whether a store may open, seat count, feature modules =====
	mux.HandleFunc("GET /api/licenses", withAdmin(handleListLicenses))
	mux.HandleFunc("POST /api/licenses", withAdmin(handleSaveLicense))
	mux.HandleFunc("DELETE /api/licenses/{serverID}", withAdmin(handleDeleteLicense))
	mux.HandleFunc("POST /api/server/license/check", handleLicenseCheck) // Store server startup/renewal check
	// ===== Operations reports (merged): per-store daily reports + cross-store summaries =====
	mux.HandleFunc("POST /api/server/stats", handleServerStats)
	mux.HandleFunc("GET /api/reports/stats", withAdmin(handleListStats))
	mux.HandleFunc("GET /api/reports/summary", withAdmin(handleReportSummary))
	mux.HandleFunc("GET /api/reports/export.csv", withAdmin(handleReportCSV))
	// ===== Remote ops (merged): heartbeats + dashboard + alerts =====
	mux.HandleFunc("POST /api/server/heartbeat", handleOpsHeartbeat)
	mux.HandleFunc("GET /api/ops/status", withAdmin(handleOpsStatus))
	mux.HandleFunc("GET /api/ops/alerts", withAdmin(handleOpsAlerts))

	// ===== Auth: mobile identity, enrollment, HMAC server login, signed channel =====
	authServer := auth.New(st, auth.Config{
		AppID: cfg.WechatAppID, AppSecret: cfg.WechatSecret,
		SMSWebhook: os.Getenv("NETBAR_SMS_WEBHOOK"),
		OneTapURL:  os.Getenv("NETBAR_ONETAP_URL"),
		Demo: cfg.MobileDemo, Secrets: serverSecrets, WithAdmin: withAdmin,
	})
	authServer.Register(mux)

	// 后台「同步到客户端」：通过签名通道通知每个在线服务端立即拉取 manifest（portal-ui 平时每 30 秒自动同步一次）。
	mux.HandleFunc("POST /api/sync", withAdmin(func(w http.ResponseWriter, r *http.Request) {
		results := authServer.PushOnline("sync", map[string]any{"source": "idc-admin"}, 10*time.Second)
		synced := 0
		for _, res := range results {
			if res.OK {
				synced++
			}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "online": len(results), "synced": synced, "results": results})
	}))

	// Locally downloaded spider images. Must be registered before the SPA
	// fallback ("GET /") or it would swallow every /assets/... request.
	mux.HandleFunc("GET /assets/{path...}", withAdminOrSigned(func(r *http.Request) string {
		return "assets:" + strings.TrimPrefix(r.URL.EscapedPath(), "/assets/")
	}, handleSpiderAsset))
	mux.HandleFunc("GET /api/ops/audit", withAdmin(handleOpsAudit))

	// The Node.js frontend build is served by this process; a hint page is shown when it is not built.
	mux.HandleFunc("GET /", handleWeb)

	log.Printf("IDC %s 服务已启动 %s，存储=%s，数据目录=%s，管理账号=%s", idcver.Version, cfg.Addr, st.Mode(), cfg.Data, adminUser)
	log.Fatal(http.ListenAndServe(cfg.Addr, httpx.Wrap("y-IDC", withCORS(mux))))
}

// withAdmin validates the admin session token from the X-Admin-Token header or the token query param.
// The login endpoint and read-only delivery endpoints bypass this middleware.
func withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("X-Admin-Token")
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if !st.SessionValid(token) {
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或会话已过期"})
			return
		}
		next(w, r)
	}
}

// withCORS allows the Node.js dev server (Vite) and the H5 mobile dev server to call the backend API cross-origin.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Admin-Token, X-Server-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleSpiderAsset serves the locally downloaded spider images from
// output/spider-assets. Resource refs are "spider-assets/<source>/assets/...",
// so /assets/spider-assets/17yoo/assets/... maps to
// output/spider-assets/17yoo/assets/... (the leading ref prefix is dropped).
// The wildcard is cleaned as an absolute path before joining so ".." cannot
// escape the assets root, and Content-Type comes from the real file extension.
func handleSpiderAsset(w http.ResponseWriter, r *http.Request) {
	raw := strings.ReplaceAll(r.PathValue("path"), "\\", "/")
	clean := path.Clean("/" + raw)
	rel := strings.TrimPrefix(clean, "/")
	rel = strings.TrimPrefix(rel, "spider-assets/")
	if rel == "" || rel == "." {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join("output", "spider-assets", filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		// Vite emits the frontend bundle under /assets/ as well, and this
		// wildcard route is more specific than the SPA fallback, so it would
		// otherwise swallow index-*.js / index-*.css and leave the console blank.
		if serveEmbedded(w, r, strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")) {
			return
		}
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(full))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeFile(w, r, full)
}

// serveEmbedded 输出内嵌前端 web/dist 中的文件；不存在返回 false。
func serveEmbedded(w http.ResponseWriter, r *http.Request, name string) bool {
	data, err := fs.ReadFile(webRoot, name)
	if err != nil {
		return false
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	return true
}

// handleWeb serves the embedded frontend build: static assets directly, all other paths fall back to index.html.
// /m/* 是移动端 H5（y-mobile build:h5 同步到 web/dist/m）的 SPA：静态文件直出，其余路径回退 m/index.html。
func handleWeb(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p == "m" || strings.HasPrefix(p, "m/") {
		if serveEmbedded(w, r, p) {
			return
		}
		if serveEmbedded(w, r, "m/index.html") {
			return
		}
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{
			"error": "移动端 H5 未构建：cd y-mobile && npm install && npm run build:h5，再执行 bash scripts/build-mobile-h5.sh 同步到 y-IDC/web/dist/m",
		})
		return
	}
	if r.URL.Path != "/" && serveEmbedded(w, r, p) {
		return
	}
	if !serveEmbedded(w, r, "index.html") {
		_, _ = w.Write([]byte(`<h1>IDC 管理后台</h1><p>后端已运行，但前端尚未内嵌（缺少 web/dist 构建产物）。构建：<code>cd web &amp;&amp; npm install &amp;&amp; npm run build</code>，再重新编译 idcd。</p><p>接口：<a href="/api/manifest">/api/manifest</a></p>`))
	}
}

// atoiOr leniently parses an integer form field; invalid values become 0.
func atoiOr(v string) int {
	n := 0
	for _, c := range strings.TrimSpace(v) {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// ===== Menu tree API =====

// handleGetMenu returns the menu tree and flat nodes for the IDC frontend and clients.
func handleGetMenu(w http.ResponseWriter, r *http.Request) {
	tree, err := st.GetMenuTree()
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	nodes, _ := st.ListMenuNodes()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tree": tree, "nodes": nodes})
}

// handleSaveMenu inserts or updates a menu node; body is a MenuNode JSON.
func handleSaveMenu(w http.ResponseWriter, r *http.Request) {
	var n protocol.MenuNode
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	if err := st.SaveMenuNode(n); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "node": n})
}

// handleDeleteMenu removes a node and its subtree.
func handleDeleteMenu(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "missing id"})
		return
	}
	if err := st.DeleteMenuNode(id); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func handleManifest(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, st.List())
}

func handleList(w http.ResponseWriter, r *http.Request) {
	list := st.List()
	kind := r.URL.Query().Get("kind")
	if kind != "" {
		filtered := make([]protocol.Resource, 0)
		for _, item := range list.Resources {
			if string(item.Kind) == kind {
				filtered = append(filtered, item)
			}
		}
		list.Resources = filtered
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	// Cap the request body to avoid accidental huge uploads; use object storage in production.
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart parse: " + err.Error()})
		return
	}
	kind := protocol.ResourceKind(r.FormValue("kind"))
	switch kind {
	case protocol.KindGame, protocol.KindApp, protocol.KindMovie, protocol.KindSkin, protocol.KindI18n,
		protocol.KindOEM, protocol.KindLayout:
	default:
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid kind"})
		return
	}
	name := r.FormValue("name")
	lang := r.FormValue("lang")
	version := r.FormValue("version")
	if version == "" {
		version = "1"
	}
	category := r.FormValue("category")
	platform := protocol.NormalizePlatform(r.FormValue("platform"))
	target := strings.TrimSpace(r.FormValue("target"))
	launchType := protocol.LaunchType(r.FormValue("launch_type"))
	meta := store.Meta{
		Code:     r.FormValue("code"),
		Source:   strings.TrimSpace(r.FormValue("source")),
		Category: category, Platform: string(platform), LaunchType: launchType, Target: target,
		LaunchArgs:   strings.TrimSpace(r.FormValue("launch_args")),
		Description:  strings.TrimSpace(r.FormValue("description")),
		Icon:         strings.TrimSpace(r.FormValue("icon")),
		Developer:    strings.TrimSpace(r.FormValue("developer")),
		Hot:          r.FormValue("hot") == "1" || strings.EqualFold(r.FormValue("hot"), "true"),
		HotScore:     atoiOr(r.FormValue("hot_score")),
		Sales:        atoiOr(r.FormValue("sales")),
		Requirements: strings.TrimSpace(r.FormValue("requirements")),
		Screenshots:  r.Form["screenshots"],
		Tags:         r.Form["tags"],
		GameURL:      strings.TrimSpace(r.FormValue("game_url")),
	}

	// Web-only entry: no file upload needed; register the URL directly.
	if target != "" && launchType == protocol.LaunchURL {
		res, err := st.AddURL(kind, name, target, version, meta)
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		recordCodeAudit(res, "upload", r.Header.Get("X-Operator"))
		httpx.WriteJSON(w, http.StatusCreated, res)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "file is required"})
		return
	}
	defer file.Close()
	buf := make([]byte, 0, header.Size)
	chunk := make([]byte, 32<<10)
	for {
		n, readErr := file.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
		}
		if readErr != nil {
			break
		}
	}

	// Layout config is a singleton: clear old layout resources on upload so the manifest has exactly one active config.
	if kind == protocol.KindLayout {
		for _, old := range st.List().Resources {
			if old.Kind == protocol.KindLayout {
				_ = st.Delete(old.ID)
			}
		}
	}

	res, err := st.Add(kind, name, lang, version, filepath.Base(header.Filename), buf, meta)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	recordCodeAudit(res, "upload", r.Header.Get("X-Operator"))
	auditOp("admin", "resource.upload", res.ID, "ok", r.RemoteAddr)
	httpx.WriteJSON(w, http.StatusCreated, res)
}

// handleUpdateMeta updates display metadata (name/category/launch args/details) without re-uploading the file.
func handleUpdateMeta(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name         string   `json:"name"`
		Code         string   `json:"code"`
		Source       string   `json:"source"`
		Category     string   `json:"category"`
		Platform     string   `json:"platform"`
		LaunchArgs   string   `json:"launch_args"`
		Description  string   `json:"description"`
		Icon         string   `json:"icon"`
		Developer    string   `json:"developer"`
		Requirements string   `json:"requirements"`
		Screenshots  []string `json:"screenshots"`
		Tags         []string `json:"tags"`
		GameURL      string   `json:"game_url"`
		Hot          bool     `json:"hot"`
		HotScore     int      `json:"hot_score"`
		Sales        int      `json:"sales"`
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	if err := st.UpdateMeta(id, store.Meta{
		Code:     body.Code,
		Source:   body.Source,
		Category: body.Category, Platform: body.Platform, LaunchArgs: body.LaunchArgs, Description: body.Description,
		Icon: body.Icon, Developer: body.Developer,
		Requirements: body.Requirements, Screenshots: body.Screenshots, Tags: body.Tags,
		GameURL: body.GameURL, Hot: body.Hot, HotScore: body.HotScore, Sales: body.Sales,
	}, body.Name); err != nil {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	for _, item := range st.List().Resources {
		if item.ID == id {
			recordCodeAudit(&item, "update", r.Header.Get("X-Operator"))
			break
		}
	}
	auditOp("admin", "resource.update", id, "ok", r.RemoteAddr)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// recordCodeAudit writes a best-effort audit entry for a resource carrying a code.
func recordCodeAudit(res *protocol.Resource, action, operator string) {
	if res == nil || res.Code == "" {
		return
	}
	if operator == "" {
		operator = "admin"
	}
	_ = st.RecordCodeAudit(store.CodeAudit{
		Code: res.Code, Action: action, ResourceID: res.ID,
		Name: res.Name, Operator: operator,
	})
}

// handleSyncRank bulk-updates hot_score/sales by resource code for leaderboard sync, leaving other fields intact.
// Body: {"entries":[{"code":"GAME-4399xxx","hot_score":98,"sales":5200}]}.
func handleSyncRank(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Entries []struct {
			Code     string `json:"code"`
			HotScore int    `json:"hot_score"`
			Sales    int    `json:"sales"`
		} `json:"entries"`
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	updated, skipped := 0, 0
	missing := []string{}
	for _, e := range body.Entries {
		n, err := st.UpdateRankByCode(e.Code, e.HotScore, e.Sales)
		if err != nil {
			skipped++
			continue
		}
		if n == 0 {
			skipped++
			if len(missing) < 30 {
				missing = append(missing, e.Code)
			}
			continue
		}
		updated += n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok": true, "updated": updated, "skipped": skipped, "missing": missing,
	})
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := st.Delete(id); err != nil {
		auditOp("admin", "resource.delete", id, "fail", r.RemoteAddr)
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	auditOp("admin", "resource.delete", id, "ok", r.RemoteAddr)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func handleFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, data, err := st.Get(id)
	if err != nil {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "resource not found"})
		return
	}
	w.Header().Set("Content-Type", contentType(res.Origin))
	w.Header().Set("X-Resource-Hash", res.Hash)
	// ServeContent natively supports Range / 206 Partial Content / resumable downloads.
	http.ServeContent(w, r, res.Origin, time.Time{}, bytes.NewReader(data))
}

// allowedConfigs is the whitelist of configurable areas, preventing arbitrary resource writes.
var allowedConfigs = map[string]bool{
	"layout":    true, // UI theme + five-area layout
	"oem":       true, // OEM configuration
	"marketing": true, // Internet-cafe marketing (ad slots)
	"menu":      true, // Menu list (top-level menus/category tabs/ordering)
	"i18n":      true, // Language packs
}

func validConfigName(name string) bool {
	if !allowedConfigs[name] {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

// handleGetConfig returns the raw JSON config for an area; 404 when not configured.
func handleGetConfig(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validConfigName(name) {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown config"})
		return
	}
	data, ok, err := st.GetConfig(name)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "not configured"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleSetConfig saves an area's JSON config (singleton, overwrites by name).
func handleSetConfig(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validConfigName(name) {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown config"})
		return
	}
	defer r.Body.Close()
	data := make([]byte, 0, 4096)
	chunk := make([]byte, 4096)
	for {
		n, err := r.Body.Read(chunk)
		if n > 0 {
			data = append(data, chunk[:n]...)
		}
		if err != nil {
			break
		}
	}
	if len(data) > 1<<20 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "config too large"})
		return
	}
	var probe any
	if err := json.Unmarshal(data, &probe); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	if err := st.SetConfig(name, data); err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "size": len(data)})
}

// handleListConfigs lists configured areas and their resource IDs for the frontend overview.
func handleListConfigs(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{}
	for _, item := range st.List().Resources {
		if item.Kind != "config" {
			continue
		}
		out[item.Name] = item.ID
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"configs": out})
}

// ===== Login & auth =====

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req protocol.AdminLoginRequest
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	if req.Username != adminUser || req.Password != adminPass {
		auditOp(req.Username, "admin.login", "/api/login", "fail", r.RemoteAddr)
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "账号或密码错误"})
		return
	}
	token := randomToken()
	exp, err := st.CreateSession(token, req.Username, "admin", 12*time.Hour)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	auditOp(req.Username, "admin.login", "/api/login", "ok", r.RemoteAddr)
	httpx.WriteJSON(w, http.StatusOK, protocol.LoginResponse{
		OK: true, Token: token, Username: req.Username, Role: "admin", ExpiresAt: exp,
	})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Admin-Token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	_ = st.DeleteSession(token)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "username": adminUser, "role": "admin"})
}

// randomToken generates a random session token (crypto/rand).
func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ===== Config as resources: each top-level menu is a JSON resource =====

// configMeta describes the code, description, and config key of each top-level menu module.
var configMeta = []struct {
	Code, Name, Desc, Config string
}{
	{"CFG-LAYOUT", "界面布局", "客户端五大区域布局（header/sidebar/search/categories/sorts/footer/ads）", "layout"},
	{"CFG-OEM", "OEM配置", "软件名称、图标、默认语言与皮肤、启动画面与技术支持邮箱", "oem"},
	{"CFG-MARKETING", "网吧营销", "广告位投放：位置/时间窗/排序/图片/跳转，生成到 layout.ads", "marketing"},
	{"CFG-MENU", "菜单列表", "一级菜单树、游戏列表、详情与启动参数的展示编排", "menu"},
	{"CFG-I18N", "语言包", "多语言词条（zh-CN/en-US 等），客户端按 lang 选择", "i18n"},
}

func handleListConfigResources(w http.ResponseWriter, r *http.Request) {
	out := make([]protocol.ConfigResource, 0, len(configMeta))
	for _, m := range configMeta {
		configID := store.ConfigID(m.Config)
		_, data, err := st.Get(configID)
		fieldCount := 0
		if err == nil {
			var probe map[string]any
			if json.Unmarshal(data, &probe) == nil {
				fieldCount = len(probe)
			}
		}
		out = append(out, protocol.ConfigResource{
			Code: m.Code, Name: m.Name, Description: m.Desc, ConfigID: configID,
			FieldCount: fieldCount,
			UpdatedAt: func() string {
				if err == nil {
					return time.Now().UTC().Format(time.RFC3339)
				}
				return ""
			}(),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"resources": out})
}

// ===== Patches (zip packages + scheduled activation) =====

func handleListPatches(w http.ResponseWriter, r *http.Request) {
	patches, err := st.ListPatches()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"patches": patches})
}

func handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := st.PatchConfig()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, cfg)
}

// handleSavePatch saves a patch: uploaded zip + scheduled effective time + activation mode.
func handleSavePatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "multipart: " + err.Error()})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "name 必填"})
		return
	}
	version := r.FormValue("version")
	if version == "" {
		version = "1"
	}
	id := strings.TrimSpace(r.FormValue("id"))
	if id == "" {
		id = "patch_" + shortHash(name+version+time.Now().Format("20060102"), 10)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "补丁 zip 文件必填"})
		return
	}
	defer file.Close()
	buf, err := io.ReadAll(file)
	if err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "读取上传文件失败: " + err.Error()})
		return
	}

	res, err := st.Add(protocol.ResourceKind("patch"), name, "", version, filepath.Base(header.Filename), buf, store.Meta{Code: r.FormValue("code"), Description: r.FormValue("description")})
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	mode := r.FormValue("mode")
	if mode == "" {
		mode = "ondemand"
	}
	enabled := r.FormValue("enabled") == "" || r.FormValue("enabled") == "1" || strings.EqualFold(r.FormValue("enabled"), "true")
	p := protocol.PatchRecord{
		ID: id, Code: res.Code, Name: name, Description: r.FormValue("description"), Version: version,
		ZipID: res.ID, Hash: res.Hash, Size: int64(len(buf)),
		EffectiveAt: strings.TrimSpace(r.FormValue("effective_at")), Mode: mode, Enabled: enabled,
	}
	// Validate the scheduled time (RFC3339); reject invalid values so clients do not fail parsing.
	if p.EffectiveAt != "" {
		if _, err := time.Parse(time.RFC3339, p.EffectiveAt); err != nil {
			httpx.WriteJSON(w, 400, map[string]string{"error": "effective_at 需为 RFC3339 格式，如 2026-12-08T10:00:00+08:00"})
			return
		}
	}
	if err := st.SavePatch(p); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, p)
}

func handleDeletePatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, _ := func() (*protocol.PatchRecord, error) {
		items, err := st.ListPatches()
		if err != nil {
			return nil, err
		}
		for _, v := range items {
			if v.ID == id {
				cp := v
				return &cp, nil
			}
		}
		return nil, nil
	}()
	if p != nil && p.ZipID != "" {
		_ = st.Delete(p.ZipID)
	}
	if err := st.DeletePatch(id); err != nil {
		httpx.WriteJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}

// ===== Special resources: update packages (idc / server / client) =====

// packageTargets is the set of ends an update package can target（组件大目录：idc / server / client；
// mobile 等移动端扩展走微信平台发布，不作为 IDC 更新目标）.
var packageTargets = map[string]bool{"idc": true, "server": true, "client": true}

func handleListPackages(w http.ResponseWriter, r *http.Request) {
	pkgs, err := st.ListPackages()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"packages": pkgs})
}

// handleSavePackage saves an update package: an explicit special-resource ID + target end + version + file.
func handleSavePackage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "multipart: " + err.Error()})
		return
	}
	id := strings.TrimSpace(r.FormValue("id"))
	name := strings.TrimSpace(r.FormValue("name"))
	target := strings.TrimSpace(r.FormValue("target"))
	version := strings.TrimSpace(r.FormValue("version"))
	if id == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "id 必填（特殊资源 ID）"})
		return
	}
	if name == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "name 必填"})
		return
	}
	if !packageTargets[target] {
		httpx.WriteJSON(w, 400, map[string]string{"error": "target 需为 idc / server / layer3 / diskless / client / cashier"})
		return
	}
	if version == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "version 必填"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "更新包文件必填"})
		return
	}
	defer file.Close()
	buf, err := io.ReadAll(file)
	if err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "读取上传文件失败: " + err.Error()})
		return
	}

	old, _ := st.GetPackage(id)
	// Drop the previous file resource first: same-name re-uploads would otherwise trip the resource-code uniqueness check.
	if old != nil && old.FileID != "" {
		_ = st.Delete(old.FileID)
	}
	code := r.FormValue("code")
	if code == "" && old != nil {
		code = old.Code
	}
	if code == "" {
		code = protocol.NewCode(protocol.ResourceCodePrefix(protocol.KindPackage, protocol.LaunchFile), string(protocol.KindPackage)+"|"+name+"|"+target)
	}
	// 资源 ID 会拼进 /api/files/{id} 的 URL 路径，不能含 '#' 等保留字符；用 version-target 区分同字节的不同目标端。
	res, err := st.Add(protocol.KindPackage, name, "", version+"-"+target, filepath.Base(header.Filename), buf, store.Meta{
		Code: code, Target: target, Description: strings.TrimSpace(r.FormValue("description")),
	})
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	enabled := r.FormValue("enabled") == "" || r.FormValue("enabled") == "1" || strings.EqualFold(r.FormValue("enabled"), "true")
	p := protocol.PackageRecord{
		ID: id, Code: res.Code, Name: name, Target: target, Version: version,
		Description: strings.TrimSpace(r.FormValue("description")), FileID: res.ID, Hash: res.Hash,
		Size: int64(len(buf)), Enabled: enabled,
	}
	if old != nil {
		p.CreatedAt = old.CreatedAt
	}
	if err := st.SavePackage(p); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, p)
}

func handleDeletePackage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, _ := st.GetPackage(id)
	if p == nil {
		httpx.WriteJSON(w, 404, map[string]string{"error": "更新包不存在"})
		return
	}
	if p.FileID != "" {
		_ = st.Delete(p.FileID)
	}
	if err := st.DeletePackage(id); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}

// handleServerUpdates receives a store server's installed package versions per target end.
func handleServerUpdates(w http.ResponseWriter, r *http.Request) {
	var u protocol.ServerUpdates
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil || u.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 必填"})
		return
	}
	if !st.ServerTokenValid(u.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	u.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := st.SaveServerUpdates(u); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

func handleListServerUpdates(w http.ResponseWriter, r *http.Request) {
	list, err := st.ListServerUpdates()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"updates": list})
}

// ===== Server login & client machine state sync =====

func handleServerLogin(w http.ResponseWriter, r *http.Request) {
	var req protocol.ServerLoginRequest
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" || req.Secret == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 与 secret 必填"})
		return
	}
	// 服务端登录必须是已登记的 serverID + 匹配的密钥；只有显式 -demo 才放行未登记的编号。
	expected, known := serverSecrets[req.ServerID]
	if !known {
		if !demoMode {
			httpx.WriteJSON(w, 401, map[string]string{"error": "未登记的服务端编号，请先在 IDC 配置 -server-secrets"})
			return
		}
	} else if expected != req.Secret {
		httpx.WriteJSON(w, 401, map[string]string{"error": "secret 错误"})
		return
	}
	token := randomToken()
	if err := st.SaveServerToken(req.ServerID, token); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	exp := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)

	sv, _ := st.GetServer(req.ServerID)
	if sv == nil {
		sv = &protocol.ServerRecord{ServerID: req.ServerID, Name: req.Name, Version: req.Version}
	} else {
		sv.Version = req.Version
		if req.Name != "" {
			sv.Name = req.Name
		}
	}
	sv.Online = true
	sv.LastLogin = time.Now().UTC().Format(time.RFC3339)
	if req.MachineN > 0 {
		sv.MachineN = req.MachineN
	}
	if err := st.SaveServer(*sv); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, protocol.ServerLoginResponse{OK: true, Token: token, ServerID: req.ServerID, ExpiresAt: exp})
}

func handleServerReport(w http.ResponseWriter, r *http.Request) {
	var req protocol.ServerReport
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 必填"})
		return
	}
	token := r.Header.Get("X-Server-Token")
	if !st.ServerTokenValid(req.ServerID, token) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	if err := st.ReplaceMachines(req.ServerID, req.Machines); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	sv, _ := st.GetServer(req.ServerID)
	if sv != nil {
		sv.Online = true
		sv.LastSync = time.Now().UTC().Format(time.RFC3339)
		if req.Version != "" {
			sv.Version = req.Version
		}
		sv.MachineN = len(req.Machines)
		_ = st.SaveServer(*sv)
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "received": len(req.Machines)})
}

func handleListServers(w http.ResponseWriter, r *http.Request) {
	list, err := st.ListServers()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"servers": list})
}

func handleGetServer(w http.ResponseWriter, r *http.Request) {
	d, err := st.ServerDetail(r.PathValue("id"))
	if err != nil || d == nil {
		httpx.WriteJSON(w, 404, map[string]string{"error": "server not found"})
		return
	}
	httpx.WriteJSON(w, 200, d)
}

// ===== Server layer3: game package manifest + update progress =====

// handleGamePackageConfig delivers the game package manifest to the layer3 server program layer3d.
// Only kind=game resources are sent: whole zip + launch config; layer3d chunks them with resumable transfers and P2P sharing.
func handleGamePackageConfig(w http.ResponseWriter, r *http.Request) {
	manifest := st.List()
	cfg := protocol.GamePackageConfig{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		ChunkSize:   4 << 20,
		Packages:    []protocol.GamePackageItem{},
	}
	for _, res := range manifest.Resources {
		if res.Kind != protocol.KindGame || res.LaunchType == protocol.LaunchURL {
			continue // Web-only entries are not downloadable game packages
		}
		cfg.Packages = append(cfg.Packages, protocol.GamePackageItem{
			ID: res.ID, Code: res.Code, Name: res.Name, Version: res.Version, Hash: res.Hash, Size: res.Size,
			Category: res.Category, Platform: res.Platform, Description: res.Description, Developer: res.Developer,
			Icon: res.Icon, Hot: res.Hot, LaunchArgs: res.LaunchArgs,
			Launch: protocol.LaunchConfig{Args: res.LaunchArgs},
		})
	}
	httpx.WriteJSON(w, 200, cfg)
}

// handleGameProgressReport receives update progress from layer3d (X-Server-Token auth).
func handleGameProgressReport(w http.ResponseWriter, r *http.Request) {
	var batch protocol.GameProgressBatch
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil || batch.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 与 reports 必填"})
		return
	}
	if !st.ServerTokenValid(batch.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	n := 0
	for _, p := range batch.Reports {
		p.ServerID = batch.ServerID
		if err := st.SaveGameProgress(p); err != nil {
			httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		n++
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "received": n})
}

// handleListGameProgress queries game update progress; accepts a path param or ?server_id=.
func handleListGameProgress(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("serverID")
	if serverID == "" {
		serverID = r.URL.Query().Get("server_id")
	}
	list, err := st.ListGameProgress(serverID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"progress": list})
}

// ===== Utility functions =====

// shortHash takes SHA-256 of the content and keeps the first n hex chars, for code generation.
func shortHash(s string, n int) string {
	sum := sha256.Sum256([]byte(s))
	h := hex.EncodeToString(sum[:])
	if n > len(h) {
		n = len(h)
	}
	return h[:n]
}

func contentType(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(lower, ".zip"):
		return "application/zip"
	default:
		return "application/octet-stream"
	}
}

// ===== Licensing =====

func handleListLicenses(w http.ResponseWriter, r *http.Request) {
	list, err := st.ListLicenses()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"licenses": list})
}

func handleSaveLicense(w http.ResponseWriter, r *http.Request) {
	var l protocol.LicenseRecord
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil || l.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 必填"})
		return
	}
	if l.ValidUntil == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "valid_until 必填"})
		return
	}
	if _, err := store.ParseTimeAny(l.ValidUntil); err != nil {
		httpx.WriteJSON(w, 400, map[string]string{"error": "valid_until 格式应为 RFC3339 或 YYYY-MM-DD"})
		return
	}
	if err := st.SaveLicense(l); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	saved, _ := st.GetLicense(l.ServerID)
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "license": saved})
}

func handleDeleteLicense(w http.ResponseWriter, r *http.Request) {
	if err := st.DeleteLicense(r.PathValue("serverID")); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// handleLicenseCheck validates store server startup/renewal (X-Server-Token auth).
// Body: {"server_id":"...","fingerprint":"optional machine fingerprint"}
func handleLicenseCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServerID    string `json:"server_id"`
		Fingerprint string `json:"fingerprint"`
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 必填"})
		return
	}
	if !st.ServerTokenValid(req.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	httpx.WriteJSON(w, 200, st.LicenseCheck(req.ServerID, req.Fingerprint))
}

// ===== Operations reports =====

// handleServerStats receives a store's daily report (X-Server-Token auth).
func handleServerStats(w http.ResponseWriter, r *http.Request) {
	var s protocol.StoreDailyStats
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil || s.ServerID == "" || s.Date == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 与 date 必填"})
		return
	}
	if !st.ServerTokenValid(s.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	if err := st.SaveStats(s); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

func handleListStats(w http.ResponseWriter, r *http.Request) {
	rows, err := st.ListStats(r.URL.Query().Get("server_id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"stats": rows})
}

func handleReportSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sum, err := st.ReportSummary(q.Get("from"), q.Get("to"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, sum)
}

// handleReportCSV exports CSV (opens directly in Excel; includes a BOM to prevent mojibake).
func handleReportCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := st.ListStats(q.Get("server_id"), q.Get("from"), q.Get("to"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	var b strings.Builder
	b.WriteString("\uFEFF日期,门店,上机次数,上机流水,商品充值流水,新增会员,活跃会员,上机时长(小时),机位数,上座率,上报时间\n")
	for _, s := range rows {
		fmt.Fprintf(&b, "%s,%s,%d,%.2f,%.2f,%d,%d,%.1f,%d,%.2f%%,%s\n",
			s.Date, s.ServerID, s.Sessions, s.Revenue, s.ShopRevenue,
			s.NewMembers, s.ActiveMembers, s.SeatHours, s.Seats, s.SeatRate()*100, s.ReportedAt)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=report.csv")
	_, _ = w.Write([]byte(b.String()))
}

// ===== Remote ops =====

// handleOpsHeartbeat receives a store server's ops heartbeat (X-Server-Token auth).
func handleOpsHeartbeat(w http.ResponseWriter, r *http.Request) {
	var h protocol.OpsHeartbeat
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&h); err != nil || h.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]string{"error": "server_id 必填"})
		return
	}
	if !st.ServerTokenValid(h.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, 401, map[string]string{"error": "服务端 token 无效"})
		return
	}
	if err := st.SaveOpsHeartbeat(h); err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

func handleOpsStatus(w http.ResponseWriter, r *http.Request) {
	ov, err := st.OpsPage()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, ov)
}

func handleOpsAlerts(w http.ResponseWriter, r *http.Request) {
	alerts, err := st.DeriveAlerts()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"alerts": alerts})
}
