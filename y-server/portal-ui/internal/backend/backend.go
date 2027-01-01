// portal-ui is the sole connection point for client machines, aggregating menus/skins/OEM/languages/updates.
// Client events are persisted (SQLite/MySQL) and forwarded to cashier/clientmgr and other business modules.
package backend

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"io"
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

	"y-IDC/protocol"

	"netbar-common/authkit"
	"netbar-common/config"
	"netbar-common/httpclient"
	"netbar-common/httpx"
	"netbar-common/taskqueue"
	"portal-ui/internal/auth"
	"portal-ui/internal/idcreport"
	"portal-ui/internal/portal"
	"portal-ui/internal/store"
	"portal-ui/internal/webui"
)

// defaultBalance is the default starting balance (in yuan) for non-member walk-ins.
const defaultBalance = 28.5

// cacheGamePool mirrors IDC game resources into portal-ui's store so the group
// game-pool query stays available even when the IDC is temporarily unreachable.
func cacheGamePool(st *store.Store, p *portal.Portal) {
	refs := p.GameCatalog()
	games := make([]store.GameInfo, 0, len(refs))
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		games = append(games, store.GameInfo{ID: ref.ID, Name: ref.Name, Category: ref.Category})
		ids = append(ids, ref.ID)
	}
	if err := st.UpsertGames(games); err != nil {
		log.Printf("缓存分组游戏池失败: %v", err)
		return
	}
	// After the first successful cache, create the built-in "all" group. On every
	// later cache its game list is refreshed to the full pool: the all group is
	// system-managed and always means "every game".
	if err := st.EnsureDefaultGroup(ids); err != nil {
		log.Printf("创建默认全部游戏分组失败: %v", err)
	}
	if err := st.SyncAllGroupGames(ids); err != nil {
		log.Printf("刷新全部游戏分组失败: %v", err)
	}
}

// portalDispatch routes inbound IDC channel messages: "sync" re-pulls the manifest
// immediately (IDC 后台「同步到客户端」), everything else goes to the auth manager.
type portalDispatch struct {
	p      *portal.Portal
	st     *store.Store
	am     *auth.Manager
	rep    *idcreport.Reporter
	mobile *mobileService
}

// reportUpdates sends the installed special-resource versions to IDC (best-effort).
func reportUpdates(p *portal.Portal, rep *idcreport.Reporter) {
	if rep == nil || !rep.Enabled() {
		return
	}
	if err := rep.SendUpdates(p.Updates()); err != nil {
		log.Printf("[update] 上报已安装版本到 IDC 失败: %v", err)
	}
}

func (d portalDispatch) Dispatch(msgType string, payload map[string]any) (any, error) {
	if msgType == "sync" {
		n, err := d.p.Sync()
		if err != nil {
			return nil, err
		}
		cacheGamePool(d.st, d.p)
		reportUpdates(d.p, d.rep)
		return map[string]any{"downloaded": n, "resources": d.p.Status()["resource_count"]}, nil
	}
	if msgType == "mobile.call" {
		if d.mobile == nil {
			return d.am.Dispatch(msgType, payload) // 兜底：基础授权门禁回显
		}
		return d.mobile.Handle(payload)
	}
	return d.am.Dispatch(msgType, payload)
}

type portalConfig struct {
	Addr           string          `json:"addr"`
	IDC            string          `json:"idc"`
	Cache          string          `json:"cache"`
	UpdatesDir     string          `json:"updates-dir"`
	Lang           string          `json:"lang"`
	DB             string          `json:"db"`
	DSN            string          `json:"dsn"`
	Cashier        string          `json:"cashier"`
	Clientmgr      string          `json:"clientmgr"`
	Diskless       string          `json:"diskless"`
	Layer3         string          `json:"layer3"`
	CashierSecret  string          `json:"cashier-secret"`
	ServerID       string          `json:"server-id"`
	ServerName     string          `json:"server-name"`
	ServerSecret   string          `json:"server-secret"`
	ReportInterval config.Duration `json:"report-interval"`
	AuthMode       string          `json:"auth-mode"`
	QRBase         string          `json:"qr-base"`
	// 看板配置键（与 portal-ui.json 共用，服务端不消费）
	Portald   string `json:"portal-ui"`
	Layer3d   string `json:"layer3d"`
	Interval  int    `json:"interval"`
	Timeout   int    `json:"timeout"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	View      int    `json:"view"`
	Bigscreen bool   `json:"bigscreen"`
	GamesAll  bool   `json:"gamesAll"`
	Debug     bool   `json:"debug"`
}

func Start(ver string) error {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 portal-ui.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg portalConfig
	if err := config.Defaults("portal-ui", &cfg); err != nil {
		return fmt.Errorf("加载默认配置失败: %w", err)
	}
	if *checkConfig {
		return config.Check("portal-ui", *configPath, "portal-ui.json", &cfg)
	}
	if err := config.Load(*configPath, "portal-ui.json", &cfg); err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	cfgFile := config.Resolve(*configPath, "portal-ui.json")
	var disklessMu sync.RWMutex
	getDiskless := func() string {
		disklessMu.RLock()
		defer disklessMu.RUnlock()
		return cfg.Diskless
	}
	setDiskless := func(u string) {
		disklessMu.Lock()
		cfg.Diskless = u
		disklessMu.Unlock()
	}
	configSnapshot := func() portalConfig {
		disklessMu.RLock()
		defer disklessMu.RUnlock()
		return cfg
	}
	persistDiskless := func(u string) error {
		p := cfgFile
		if p == "" {
			if exe, err := os.Executable(); err == nil {
				p = filepath.Join(filepath.Dir(exe), "portal-ui.json")
			} else {
				p = "portal-ui.json"
			}
		}
		raw := map[string]any{}
		if data, err := os.ReadFile(p); err == nil {
			if err := json.Unmarshal(data, &raw); err != nil {
				return fmt.Errorf("解析 %s 失败: %w", p, err)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		raw["diskless"] = u
		out, err := json.MarshalIndent(raw, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(p, append(out, '\n'), 0o644)
	}

	p, err := portal.New(cfg.IDC, cfg.Cache)
	if err != nil {
		return fmt.Errorf("初始化portal失败: %w", err)
	}
	p.SetVersion(ver)
	p.SetUpdatesDir(cfg.UpdatesDir)
	st, err := store.Open(cfg.DB, cfg.DSN)
	if err != nil {
		return fmt.Errorf("打开事件数据库失败: %w", err)
	}
	defer st.Close()

	// Identity core: tokens, grants, QR tickets. storeID follows the IDC server id
	// (one portal = one store); in standalone mode it defaults to "local".
	authStoreID := cfg.ServerID
	if authStoreID == "" {
		authStoreID = "local"
	}
	am := auth.New(st, authStoreID, cfg.AuthMode)
	am.SetQRBase(cfg.QRBase)
	log.Printf("[auth] 鉴权模式=%s，门店=%s，令牌与授权表已就绪，二维码根地址=%q", am.Mode(), authStoreID, cfg.QRBase)

	// Forwarder delivers client events to business modules (best-effort; failures do not affect persistence or report acknowledgment).
	fw := &forwarder{cashier: cfg.Cashier, clientmgr: cfg.Clientmgr, st: st}

	// SSE 实时推送与持久化任务队列：客户端可经 /api/events/stream 立即收到新指令，
	// 回写 clientmgr 等异步动作由 task_queue 持久化并在失败时指数退避重试。
	broker := httpx.NewSSEBroker(32)
	fw.broker = broker
	qctx, qcancel := context.WithCancel(context.Background())
	defer qcancel()
	queue, qerr := taskqueue.New(st, taskqueue.Options{Poll: 2 * time.Second, Workers: 2, MaxAttempts: 4})
	if qerr != nil {
		log.Printf("[queue] 初始化任务队列失败（降级为同步执行）: %v", qerr)
		queue = nil
	} else {
		fw.queue = queue
		queue.Register("command.result_sync", func(ctx context.Context, payload string) error {
			var p struct {
				CommandID string `json:"command_id"`
				Result    string `json:"result"`
				Success   bool   `json:"success"`
			}
			if err := json.Unmarshal([]byte(payload), &p); err != nil || p.CommandID == "" {
				return err
			}
			fw.syncCommandResult(p.CommandID, p.Result, p.Success)
			return nil
		})
		queue.Start(qctx)
	}

	// IDC server login + periodic client status reporting (degraded mode: failures do not affect the main flow).
	reporter := idcreport.New(cfg.IDC, cfg.ServerID, cfg.ServerName, ver, cfg.ServerSecret, cfg.Clientmgr)
	mobileCalls := newMobileService(st, am, p, fw, reporter, configSnapshot)
	reporter.SetDispatcher(portalDispatch{p: p, st: st, am: am, rep: reporter, mobile: mobileCalls}) // IDC channel -> 同步 / 鉴权（qr.lookup/approve, mobile.call）
	if reporter.Enabled() {
		go reporter.Run(time.Duration(cfg.ReportInterval))
		go reporter.RunChannel() // signed outbound channel for mobile/QR relay
		// License check + ops heartbeat (component health comes from the module connection hub).
		go reporter.RunOps(60*time.Second, func() *protocol.OpsHeartbeat {
			hb := &protocol.OpsHeartbeat{Components: []protocol.ComponentHealth{}}
			for name, status := range p.Modules() {
				// Normalize hub status to the protocol's up/degraded/down.
				st := "down"
				switch status {
				case "online", "up", "ok", "connected":
					st = "up"
				case "degraded", "slow":
					st = "degraded"
				}
				hb.Components = append(hb.Components, protocol.ComponentHealth{Name: name, Status: st})
			}
			return hb
		})
		// Daily stats: aggregate billing, report every 6 hours (idempotent overwrite for the same day).
		go reporter.RunStats(6*time.Hour, func() *protocol.StoreDailyStats {
			return collectDailyStats(cfg.Cashier, cfg.Clientmgr)
		})
	}

	// 启动前强制校验授权：启用 IDC 上报的门店在授权无效或无法校验时直接阻断启动，
	// 不再仅记录日志后继续提供本地服务。单机模式（未配置 server-id）不校验。
	if reporter.Enabled() {
		lic, err := reporter.CheckLicense()
		if err := startupLicenseError(lic, err); err != nil {
			return fmt.Errorf("授权校验失败，阻断启动: %w", err)
		}
		log.Printf("[auth] 启动授权校验通过：机位 %d，有效期至 %s", lic.Seats, lic.ValidUntil)
	}

	// 授权闸门：授权无效时拒绝收银与会员充值（未启用 IDC 上报的单机模式不拦）。
	licGate := func(h http.HandlerFunc) http.HandlerFunc { return licenseGate(reporter.License, h) }

	// Sync IDC resources once at startup.
	n, err := p.Sync()
	if err != nil {
		log.Printf("首次同步 IDC 失败（将重试）: %v", err)
	} else {
		log.Printf("首次同步完成，新增/更新 %d 个资源", n)
	}
	cacheGamePool(st, p)
	reportUpdates(p, reporter)

	// Background incremental sync every 30 seconds (via layer3 middle layer).
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for range t.C {
			if n, err := p.Sync(); err == nil {
				if n > 0 {
					log.Printf("增量同步 %d 个资源", n)
					broker.Publish("events", "sync", map[string]any{"updated": n})
				}
				// Refresh the group game pool on every successful sync, even when the
				// manifest changed without new downloads (resources already cached).
				cacheGamePool(st, p)
				reportUpdates(p, reporter)
			}
			// Push billing alerts (low balance / low time) proactively to seats.
			pushCashierAlerts(fw, st, broker)
		}
	}()

	mux := http.NewServeMux()
	// Auth endpoints (login, QR tickets, grants, end provisioning).
	am.Register(mux)
	// 机器级令牌签发：HMAC 签名换取短期 nbp_e_ machine 令牌。
	mux.HandleFunc("POST /api/auth/machine/token", am.HandleMachineToken(cfg.ServerSecret))
	httpx.RegisterMetrics(mux, "portal-ui", ver)
	// SSE 实时推送：新指令/同步/指令结果立即推送，客户端无需等待下一轮轮询。
	// 鉴权沿用机器级令牌或 HMAC 签名（action=events），compat 模式下允许匿名连接。
	mux.HandleFunc("GET /api/events/stream", am.MachineGuard(cfg.ServerSecret, func(r *http.Request) string {
		return "events"
	}, broker.Handle("events", 15*time.Second)))
	mux.HandleFunc("GET /api/queue/stats", func(w http.ResponseWriter, r *http.Request) {
		if queue == nil {
			httpx.WriteJSON(w, 200, map[string]any{"enabled": false})
			return
		}
		stats, err := queue.Stats()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"enabled": true, "stats": stats})
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		stt := p.Status()
		stt["idc_report"] = reporter.Status()
		httpx.WriteJSON(w, 200, stt)
	})
	// License status: cached result of the latest IDC check, for on-site troubleshooting of whether the shop can open.
	mux.HandleFunc("GET /api/license", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"license": reporter.License(), "report": reporter.Status()})
	})
	mux.HandleFunc("GET /api/bootstrap", am.MachineGuard(cfg.ServerSecret, func(r *http.Request) string {
		return "bootstrap"
	}, func(w http.ResponseWriter, r *http.Request) {
		l := r.URL.Query().Get("lang")
		if l == "" {
			l = cfg.Lang
		}
		// Rewrite relative image paths into absolute URLs under this portal-ui host
		// so browsers can fetch them through /api/assets. Launch fields (Target,
		// GameURL) and the group filter logic are untouched.
		writeBoot := func(resp portal.BootResponse) {
			portal.RewriteBootAssets(&resp, r.Host)
			portal.SignBootAssetURLs(&resp, cfg.ServerSecret)
			httpx.WriteJSON(w, 200, resp)
		}
		machineID := r.URL.Query().Get("machine_id")
		if machineID == "" {
			writeBoot(p.Boot(l))
			return
		}
		g, err := st.MachineGroup(machineID)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		if g == nil {
			// Not in any group: full catalog (backwards compatible).
			writeBoot(p.Boot(l))
			return
		}
		gameIDs := []string{}
		if games, ok := g["games"].([]map[string]any); ok {
			for _, item := range games {
				if id, ok := item["id"].(string); ok {
					gameIDs = append(gameIDs, id)
				}
			}
		}
		group := map[string]any{
			"id": g["id"], "name": g["name"], "disk_image": g["disk_image"],
		}
		writeBoot(p.BootForGroup(l, gameIDs, group))
	}))
	// Image proxy: /api/assets/<path> -> <idc>/assets/<path>. The browser cannot
	// reach idcd directly, and <img> cannot carry auth headers, so portal-ui fetches
	// the image with the shared HTTP client and streams it back with the original
	// Content-Type. A short Cache-Control keeps repeated icons cheap without a
	// bounded in-memory cache.
	mux.HandleFunc("GET /api/assets/", am.MachineGuard(cfg.ServerSecret, func(r *http.Request) string {
		return "assets:" + strings.TrimPrefix(r.URL.EscapedPath(), "/api/assets/")
	}, func(w http.ResponseWriter, r *http.Request) {
		// EscapedPath preserves the browser's %XX encoding (e.g. Chinese dirs),
		// so the upstream idcd request keeps the exact same escaped path.
		rel := strings.TrimPrefix(r.URL.EscapedPath(), "/api/assets/")
		if rel == "" {
			http.NotFound(w, r)
			return
		}
		ts := time.Now().Unix()
		const actor = "portal-assets"
		upstream := strings.TrimRight(cfg.IDC, "/") + "/assets/" + rel +
			"?ts=" + strconv.FormatInt(ts, 10) + "&machine_id=" + actor +
			"&sig=" + authkit.MachineSign(cfg.ServerSecret, "assets:"+rel, actor, ts)
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstream, nil)
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		resp, err := p.HTTPClient().Do(req)
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		defer resp.Body.Close()
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	// Client-machine groups: one machine belongs to at most one group; the group
	// decides which games are shown and which diskless image is booted.
	mux.HandleFunc("GET /api/groups", func(w http.ResponseWriter, r *http.Request) {
		groups, err := st.Groups()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"groups": groups})
	})
	mux.HandleFunc("POST /api/groups", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name        string `json:"name"`
			DiskImage   string `json:"disk_image"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "name 必填"})
			return
		}
		g, err := st.CreateGroup(req.Name, req.DiskImage, req.Description)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "group": g})
	})
	// Literal paths win over /api/groups/{id} in the Go 1.22 ServeMux.
	mux.HandleFunc("GET /api/groups/games", func(w http.ResponseWriter, r *http.Request) {
		games, err := st.GroupGamesForSearch(r.URL.Query().Get("query"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"games": games})
	})
	mux.HandleFunc("GET /api/groups/machine", func(w http.ResponseWriter, r *http.Request) {
		g, err := st.MachineGroup(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"group": g})
	})
	mux.HandleFunc("GET /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		g, err := st.Group(r.PathValue("id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		if g == nil {
			httpx.WriteJSON(w, 404, map[string]any{"error": "分组不存在"})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"group": g})
	})
	mux.HandleFunc("PUT /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name        string `json:"name"`
			DiskImage   string `json:"disk_image"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "name 必填"})
			return
		}
		if err := st.UpdateGroup(r.PathValue("id"), req.Name, req.DiskImage, req.Description); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("DELETE /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeleteGroup(r.PathValue("id")); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/groups/{id}/games", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			GameIDs []string `json:"game_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := st.SetGroupGames(r.PathValue("id"), req.GameIDs); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/groups/{id}/join", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "machine_id 必填"})
			return
		}
		if err := st.JoinGroup(req.MachineID, r.PathValue("id")); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/groups/{id}/leave", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "machine_id 必填"})
			return
		}
		if err := st.LeaveGroup(req.MachineID); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/modules", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, p.Modules())
	})
	// 四块核心业务汇总（补丁服务 plugind 不在其中，供 IDC 营销模块单独汇总）。
	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, collectOverview(configSnapshot()))
	})
	// 无盘服务器地址查询/配置（持久化到 portal-ui.json 的 diskless 字段）。
	mux.HandleFunc("GET /api/diskless/config", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"diskless": getDiskless(), "config_file": cfgFile})
	})
	mux.HandleFunc("PUT /api/diskless/config", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Diskless string `json:"diskless"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": "请求体格式错误"})
			return
		}
		u := strings.TrimRight(strings.TrimSpace(req.Diskless), "/")
		pu, err := url.Parse(u)
		if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "无盘服务器地址需为 http(s)://host:port"})
			return
		}
		if err := persistDiskless(u); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": "保存配置失败: " + err.Error()})
			return
		}
		setDiskless(u)
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "diskless": u})
	})
	// Patch config proxy: client patchers fetch IDC patch config through this program (clients do not connect to IDC directly).
	mux.HandleFunc("GET /api/patches/config", func(w http.ResponseWriter, r *http.Request) {
		data, err := reporter.PatchConfig()
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(data)
	})
	// Patch apply results from client patchers (recorded in the events table for version distribution tracking).
	mux.HandleFunc("POST /api/patches/apply-result", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID        string `json:"id"`
			Code      string `json:"code"`
			Hash      string `json:"hash"`
			ZipID     string `json:"zip_id"`
			NodeID    string `json:"node_id"`
			Source    string `json:"source"`
			AppliedAt string `json:"applied_at"`
			OK        bool   `json:"ok"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.NodeID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "id 与 node_id 必填"})
			return
		}
		raw, _ := json.Marshal(req)
		if err := st.SaveEvent("PATCHAPPLY-"+req.ID+"-"+req.Hash, req.NodeID, "patch_applied", string(raw)); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// Connection topology status: JSON API for testing, HTML page for an at-a-glance view of connections and counts.
	mux.HandleFunc("GET /api/connections", func(w http.ResponseWriter, r *http.Request) {
		rep := p.Connections()
		rep.ClientsOnline = p.ClientCount()
		httpx.WriteJSON(w, 200, rep)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webui.StatusPage()))
	})
	// Phone-side QR confirmation page: the URL embedded in every QR payload.
	mux.HandleFunc("GET /qrlogin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webui.QRLoginPage()))
	})
	// 移动端 H5 扫码兜底页：/m/scan 与 /qrlogin 同一确认逻辑（/m/ 是 y-IDC 托管的 H5 路径）。
	mux.HandleFunc("GET /m/scan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webui.QRLoginPage()))
	})
	// On-screen QR display: shared by client UI, cashier, dashboard and console.
	mux.HandleFunc("GET /qrshow", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webui.QRShowPage()))
	})
	// Diskless program (disklessd) calls this endpoint before boot to verify seat authorization.
	mux.HandleFunc("POST /api/diskless/auth", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("machine_id")
		if id == "" {
			id = r.FormValue("machine_id")
		}
		// Demo version only validates the format; production should check the license service.
		out := map[string]any{"ok": true, "authorized": id != "", "machine_id": id}
		if id != "" {
			g, err := st.MachineGroup(id)
			if err != nil {
				httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
				return
			}
			if g != nil {
				out["disk_image"] = g["disk_image"]
				out["group"] = map[string]any{
					"id": g["id"], "name": g["name"], "disk_image": g["disk_image"],
				}
			}
		}
		httpx.WriteJSON(w, 200, out)
	})
	mux.HandleFunc("POST /api/sync", func(w http.ResponseWriter, r *http.Request) {
		n, err := p.Sync()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		// Refresh the group game pool after sync.
		cacheGamePool(st, p)
		reportUpdates(p, reporter)
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "downloaded": n})
	})

	// Client daemon reports events: persist + forward to business modules.
	mux.HandleFunc("POST /api/agent/events", func(w http.ResponseWriter, r *http.Request) {
		var events []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		saved := 0
		for _, e := range events {
			id, _ := e["id"].(string)
			typ, _ := e["type"].(string)
			if id == "" || typ == "" {
				continue
			}
			payload := map[string]any{}
			if pm, ok := e["payload"].(map[string]any); ok {
				payload = pm
			}
			machineID, _ := payload["machine_id"].(string)
			raw, _ := json.Marshal(payload)
			if err := st.SaveEvent(id, machineID, typ, string(raw)); err == nil {
				saved++
			}
			fw.dispatch(typ, payload)
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "received": len(events), "saved": saved})
	})
	mux.HandleFunc("GET /api/agent/events", func(w http.ResponseWriter, r *http.Request) {
		events, err := st.Events()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"events": events})
	})
	// Client daemon machine report: running machine + client version, forwarded to clientmgr as a heartbeat.
	mux.HandleFunc("POST /api/agent/machine", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			Version   string `json:"version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "machine_id 必填"})
			return
		}
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		fw.reportMachine(req.MachineID, ip, req.Version)
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})

	// Client daemon polls remote commands: delivered from the DB (admin UI/ops can create via POST /api/commands).
	mux.HandleFunc("GET /api/agent/commands", func(w http.ResponseWriter, r *http.Request) {
		machineID := r.URL.Query().Get("machine_id")
		if machineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
			return
		}
		commands, err := st.PendingCommands(machineID)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"commands": commands})
	})
	mux.HandleFunc("POST /api/agent/commands/{id}/ack", func(w http.ResponseWriter, r *http.Request) {
		if err := st.AckCommand(r.PathValue("id")); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// Persist execution results reported by clients (also forwarded to clientmgr).
	mux.HandleFunc("POST /api/agent/commands/{id}/result", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Result  string `json:"result"`
			Success bool   `json:"success"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		if err := st.CompleteCommand(r.PathValue("id"), req.Result, req.Success); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		// Sync the result to clientmgr (admin backend queries command history).
		fw.forwardCommandResult(map[string]any{
			"command_id": r.PathValue("id"), "result": req.Result, "success": req.Success,
		})
		broker.Publish("events", "command_result", map[string]any{
			"command_id": r.PathValue("id"), "result": req.Result, "success": req.Success,
		})
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// Command history query (by seat, includes results). Note: clients fetch pending commands via /api/agent/commands.
	mux.HandleFunc("GET /api/commands", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Commands(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"commands": list})
	})
	mux.HandleFunc("GET /api/commands/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := st.CommandStats()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, stats)
	})
	// Server-side creation of remote commands (lock/logoff/reboot/broadcast), queued here and pulled by the daemon.
	mux.HandleFunc("POST /api/commands", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			Action    string `json:"action"`
			Payload   struct {
				Message string `json:"message"`
			} `json:"payload"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Action == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 与 action 必填"})
			return
		}
		payload := "{}"
		if req.Payload.Message != "" {
			b, _ := json.Marshal(req.Payload)
			payload = string(b)
		}
		cmd, err := st.CreateCommand(req.MachineID, req.Action, payload)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		broker.Publish("events", "command", map[string]any{"machine_id": req.MachineID, "command": cmd})
		// Also sync a copy to clientmgr (admin backend queries history by seat; IDs match this program).
		if _, err := fw.postJSON(fw.clientmgr+"/api/commands", map[string]any{
			"id": cmd["id"], "machine_id": req.MachineID, "action": req.Action, "payload": req.Payload,
		}); err != nil {
			log.Printf("clientmgr指令同步失败: %v", err)
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "command": cmd})
	})

	// Cashier proxy: client daemons query a seat's live session (balance/remaining time) through this endpoint.
	mux.HandleFunc("GET /api/billing/session", func(w http.ResponseWriter, r *http.Request) {
		machineID := r.URL.Query().Get("machine_id")
		if machineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
			return
		}
		resp, err := http.Get(cfg.Cashier + "/api/session?machine_id=" + machineID)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "cashier不可用: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		httpx.WriteJSON(w, resp.StatusCode, out)
	})

	// Member proxy: cashier registration/recharge and client balance queries reach cashierd through this program.
	mux.HandleFunc("GET /api/member", func(w http.ResponseWriter, r *http.Request) {
		account := r.URL.Query().Get("account")
		if account == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
			return
		}
		resp, err := http.Get(cfg.Cashier + "/api/members?account=" + url.QueryEscape(account))
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "cashier不可用: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		httpx.WriteJSON(w, resp.StatusCode, out)
	})
	mux.HandleFunc("POST /api/member/recharge", licGate(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Account string  `json:"account"`
			Amount  float64 `json:"amount"`
			Memo    string  `json:"memo"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
			return
		}
		body, _ := json.Marshal(map[string]any{"amount": req.Amount, "memo": req.Memo})
		resp, err := http.Post(fmt.Sprintf("%s/api/members/%s/recharge", cfg.Cashier, url.PathEscape(req.Account)),
			"application/json", bytes.NewReader(body))
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "cashier不可用: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		// Renewal: extend an in-progress session by the topped-up amount. The cashier
		// recharge reference makes repeated notifications idempotent in cashierd.
		if resp.StatusCode == http.StatusOK {
			m, _ := out["member"].(map[string]any)
			reference, _ := m["reference"].(string)
			renewBody, _ := json.Marshal(map[string]any{
				"account": req.Account, "amount": req.Amount, "reference": reference,
			})
			if rr, err := statsHTTP.Post(cfg.Cashier+"/api/session/renew", "application/json", bytes.NewReader(renewBody)); err == nil {
				var renew map[string]any
				_ = json.NewDecoder(rr.Body).Decode(&renew)
				rr.Body.Close()
				if rr.StatusCode == http.StatusOK {
					out["renewal"] = renew
				} else {
					log.Printf("会员充值后续费失败: HTTP %d %v", rr.StatusCode, renew["error"])
				}
			} else {
				log.Printf("会员充值后续费失败: %v", err)
			}
		}
		httpx.WriteJSON(w, resp.StatusCode, out)
	}))

	// ---------------------------------------------------------------- Cashier proxy
	// The cashier console never connects to MySQL or individual modules; it talks
	// only to portald. A shared secret can be required for these endpoints.
	cashierHTTP := httpclient.NoProxy(5 * time.Second)
	gate := func(h http.HandlerFunc) http.HandlerFunc { return licGate(cashierGate(cfg.CashierSecret, h)) }
	proxy := func(target string) http.HandlerFunc {
		return gate(func(w http.ResponseWriter, r *http.Request) { proxyRequest(w, r, target, cashierHTTP) })
	}
	mux.HandleFunc("GET /api/cashier/machines", proxy(cfg.Clientmgr+"/api/machines"))
	mux.HandleFunc("GET /api/cashier/sessions", proxy(cfg.Cashier+"/api/sessions"))
	mux.HandleFunc("GET /api/cashier/session", proxy(cfg.Cashier+"/api/session"))
	mux.HandleFunc("POST /api/cashier/checkin", gate(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		proxyRequest(w, r, cfg.Cashier+"/api/checkin", cashierHTTP)
		var req struct {
			MachineID string `json:"machine_id"`
			Account   string `json:"account"`
		}
		_ = json.Unmarshal(body, &req)
		fw.markHeartbeat(req.MachineID)
	}))
	mux.HandleFunc("POST /api/cashier/checkout", gate(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		proxyRequest(w, r, cfg.Cashier+"/api/checkout", cashierHTTP)
		var req struct {
			MachineID string `json:"machine_id"`
			Account   string `json:"account"`
		}
		_ = json.Unmarshal(body, &req)
		fw.markHeartbeat(req.MachineID)
	}))
	mux.HandleFunc("POST /api/cashier/switch", gate(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("session_id")
		if id == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "session_id 必填"})
			return
		}
		proxyRequest(w, r, cfg.Cashier+"/api/sessions/"+url.PathEscape(id)+"/switch", cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/member", proxy(cfg.Cashier+"/api/members"))
	mux.HandleFunc("POST /api/cashier/recharge", gate(func(w http.ResponseWriter, r *http.Request) {
		account := r.URL.Query().Get("account")
		if account == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
			return
		}
		proxyRequest(w, r, cfg.Cashier+"/api/members/"+url.PathEscape(account)+"/recharge", cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/identity", proxy(cfg.Cashier+"/api/identity"))
	mux.HandleFunc("GET /api/cashier/identity-logs", proxy(cfg.Cashier+"/api/identity/logs"))
	// P1 front-desk back office proxies (orders, ledger, deposits, shifts, reports).
	mux.HandleFunc("GET /api/cashier/orders", proxy(cfg.Cashier+"/api/orders"))
	mux.HandleFunc("GET /api/cashier/orders/{id}", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/orders/"+url.PathEscape(r.PathValue("id")), cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/orders/{id}/refund", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/orders/"+url.PathEscape(r.PathValue("id"))+"/refund", cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/orders/{id}/settle", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/orders/"+url.PathEscape(r.PathValue("id"))+"/settle", cashierHTTP)
	}))
	mux.HandleFunc("GET /api/cashier/members/{account}/ledger", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/members/"+url.PathEscape(r.PathValue("account"))+"/ledger", cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/deposits", proxy(cfg.Cashier+"/api/deposits"))
	mux.HandleFunc("GET /api/cashier/deposits", proxy(cfg.Cashier+"/api/deposits"))
	mux.HandleFunc("POST /api/cashier/deposits/{id}/refund", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/deposits/"+url.PathEscape(r.PathValue("id"))+"/refund", cashierHTTP)
	}))
	mux.HandleFunc("POST /api/cashier/shifts/open", proxy(cfg.Cashier+"/api/shifts/open"))
	mux.HandleFunc("GET /api/cashier/shifts/current", proxy(cfg.Cashier+"/api/shifts/current"))
	mux.HandleFunc("POST /api/cashier/shifts/{id}/close", gate(func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, cfg.Cashier+"/api/shifts/"+url.PathEscape(r.PathValue("id"))+"/close", cashierHTTP)
	}))
	mux.HandleFunc("GET /api/cashier/shifts", proxy(cfg.Cashier+"/api/shifts"))
	mux.HandleFunc("GET /api/cashier/reports/daily", proxy(cfg.Cashier+"/api/reports/daily"))

	mux.HandleFunc("GET /api/files/{id}", am.MachineGuard(cfg.ServerSecret, func(r *http.Request) string {
		return "file:" + r.PathValue("id")
	}, func(w http.ResponseWriter, r *http.Request) {
		data, ok := p.LocalFile(r.PathValue("id"))
		if !ok {
			httpx.WriteJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(data)
	}))

	log.Printf("portal %s 已启动 %s，IDC=%s，事件库=%s，收银台=%s", ver, cfg.Addr, cfg.IDC, st.Mode(), cfg.Cashier)
	return http.ListenAndServe(cfg.Addr, httpx.Wrap("portal-ui", mux))
}

// forwarder forwards client events to business modules.
type forwarder struct {
	cashier   string
	clientmgr string
	st        *store.Store
	client    http.Client
	queue     *taskqueue.Queue
	broker    *httpx.SSEBroker
}

// dispatch routes events by type. checkin/checkout need the return value for cross-module coordination,
// so they run synchronously; other events are dispatched asynchronously (not blocking the client's report response).
func (f *forwarder) dispatch(eventType string, payload map[string]any) {
	machineID, _ := payload["machine_id"].(string)
	switch eventType {
	case "checkin":
		account, _ := payload["account"].(string)
		f.checkin(machineID, account)
		f.markHeartbeat(machineID)
	case "checkout":
		f.checkout(machineID)
		f.markHeartbeat(machineID)
	case "command_result":
		f.forwardCommandResult(payload)
	case "call":
		message, _ := payload["message"].(string)
		f.callStaff(machineID, message)
		f.markHeartbeat(machineID)
	case "heartbeat", "game_launch", "game_exit", "launch_failed", "session_restored":
		f.markHeartbeat(machineID)
	}
}

// forwardCommandResult writes client-reported command results to clientmgr.
// When the task queue is available the forward is persisted and retried on failure;
// otherwise it falls back to a synchronous best-effort POST.
func (f *forwarder) forwardCommandResult(payload map[string]any) {
	commandID, _ := payload["command_id"].(string)
	if commandID == "" {
		return
	}
	result, _ := payload["result"].(string)
	success, _ := payload["success"].(bool)
	if f.queue != nil {
		raw, _ := json.Marshal(map[string]any{"command_id": commandID, "result": result, "success": success})
		if _, err := f.queue.Enqueue(context.Background(), "command.result_sync", string(raw), time.Time{}, 0); err != nil {
			log.Printf("指令结果入队失败（降级同步）: %v", err)
			f.syncCommandResult(commandID, result, success)
		}
		return
	}
	f.syncCommandResult(commandID, result, success)
}

func (f *forwarder) syncCommandResult(commandID, result string, success bool) {
	if _, err := f.postJSON(fmt.Sprintf("%s/api/commands/%s/result", f.clientmgr, url.PathEscape(commandID)),
		map[string]any{"result": result, "success": success}); err != nil {
		log.Printf("回写指令执行结果失败（command=%s）: %v", commandID, err)
	}
}

// pushCashierAlerts fetches cashier alerts and delivers them to the target seats (each alert pushed once).
func pushCashierAlerts(fw *forwarder, st *store.Store, broker *httpx.SSEBroker) {
	resp, err := fw.getJSON(fw.cashier + "/api/alerts")
	if err != nil {
		return
	}
	alerts, _ := resp["alerts"].([]any)
	for _, item := range alerts {
		a, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := a["id"].(string)
		machineID, _ := a["machine_id"].(string)
		message, _ := a["message"].(string)
		if id == "" || machineID == "" {
			continue
		}
		// Deduplication is persisted in the event DB, so a restart never re-pushes an old alert.
		first, err := st.MarkAlertDispatched(machineID, id)
		if err != nil {
			log.Printf("记录计费预警去重失败: %v", err)
			continue
		}
		if !first {
			continue
		}
		// Deliver via this program's command queue (c-guardian polls or receives SSE).
		cmd, err := st.CreateCommand(machineID, "billing_alert",
			fmt.Sprintf(`{"message":%q}`, message))
		if err != nil {
			log.Printf("下发计费预警失败: %v", err)
			continue
		}
		if broker != nil {
			broker.Publish("events", "command", map[string]any{"machine_id": machineID, "command": cmd})
		}
	}
}

// checkin (start session): look up the member balance first (use it if the member exists), then create a cashier session.
func (f *forwarder) checkin(machineID, account string) {
	if machineID == "" {
		return
	}
	balance := 0.0
	level := ""
	memberFound := false
	if account != "" {
		if m, err := f.member(account); err == nil {
			balance, _ = m["balance"].(float64)
			level, _ = m["level"].(string)
			memberFound = true
		}
	}
	if !memberFound {
		balance = defaultBalance
	}
	_, err := f.postJSON(f.cashier+"/api/checkin", map[string]any{
		"machine_id": machineID, "account": account, "balance": balance, "member_level": level,
	})
	if err != nil {
		log.Printf("转发计费上机失败: %v", err)
		return
	}
}

// checkout (end session): settle the cashier session and deduct the actual charge from the member balance.
func (f *forwarder) checkout(machineID string) {
	if machineID == "" {
		return
	}
	resp, err := f.postJSON(f.cashier+"/api/checkout", map[string]any{"machine_id": machineID})
	if err != nil {
		log.Printf("转发计费下机失败: %v", err)
		return
	}
	sess, _ := resp["session"].(map[string]any)
	if sess == nil {
		return
	}
	account, _ := sess["account"].(string)
	charged, _ := sess["charged"].(float64)
	if account == "" || charged <= 0 {
		return
	}
	// Member deduction: log an error on insufficient balance (does not block checkout; reconciliation is authoritative).
	if _, err := f.postJSON(fmt.Sprintf("%s/api/members/%s/consume", f.cashier, account), map[string]any{
		"amount": charged,
		"memo":   fmt.Sprintf("机位 %s 上机消费", machineID),
	}); err != nil {
		log.Printf("会员余额扣款失败（account=%s, charged=%.2f）: %v", account, charged, err)
	}
}

// member queries a member's balance and tier; returns an error if the member does not exist.
func (f *forwarder) member(account string) (map[string]any, error) {
	resp, err := f.getJSON(fmt.Sprintf("%s/api/members?account=%s", f.cashier, url.QueryEscape(account)))
	if err != nil {
		return nil, err
	}
	m, _ := resp["member"].(map[string]any)
	if m == nil {
		return nil, fmt.Errorf("会员 %s 不存在", account)
	}
	return m, nil
}

func (f *forwarder) markHeartbeat(machineID string) {
	f.reportMachine(machineID, "", "")
}

// reportMachine sends a machine heartbeat to clientmgr; ip/version only overwrite stored values when non-empty.
func (f *forwarder) reportMachine(machineID, ip, version string) {
	if machineID == "" {
		return
	}
	f.post(f.clientmgr+"/api/machines/heartbeat", map[string]any{
		"machine_id": machineID, "ip": ip, "version": version,
	}, "客户机心跳")
}

// callStaff turns a customer call event into a workbench command so the network-staff side can see and close the loop.
func (f *forwarder) callStaff(machineID, message string) {
	if machineID == "" || message == "" {
		return
	}
	cmd, err := f.st.CreateCommand(machineID, "call_staff", fmt.Sprintf(`{"message":%q}`, message))
	if err != nil {
		log.Printf("呼叫指令落库失败: %v", err)
		return
	}
	if f.broker != nil {
		f.broker.Publish("events", "command", map[string]any{"machine_id": machineID, "command": cmd})
	}
	if _, err := f.postJSON(f.clientmgr+"/api/commands", map[string]any{
		"id": cmd["id"], "machine_id": machineID, "action": "call_staff", "payload": map[string]any{"message": message},
	}); err != nil {
		log.Printf("呼叫指令同步clientmgr失败: %v", err)
	}
}

// postJSON performs a synchronous POST and decodes the JSON response.
func (f *forwarder) postJSON(url string, body any) (map[string]any, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("HTTP %d: %v", resp.StatusCode, out["error"])
	}
	return out, nil
}

// getJSON performs a synchronous GET and decodes the JSON response.
func (f *forwarder) getJSON(url string) (map[string]any, error) {
	resp, err := f.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("HTTP %d: %v", resp.StatusCode, out["error"])
	}
	return out, nil
}

// cashierGate enforces the shared secret on cashier proxy endpoints.
// An empty secret disables the cashier API entirely: an open cashier API lets anyone on the LAN issue cards and top up balances.
func cashierGate(secret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if secret == "" {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "收银端未配置共享密钥（portal-ui -cashier-secret），收银接口已停用"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Cashier-Token")), []byte(secret)) != 1 {
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": "收银端令牌无效"})
			return
		}
		next(w, r)
	}
}

// startupLicenseError converts a startup license check result into a blocking error.
// A nil result with nil error means standalone mode (IDC reporting disabled).
func startupLicenseError(lic *protocol.LicenseCheckResult, err error) error {
	if err != nil {
		return fmt.Errorf("无法连接 IDC 或校验失败: %w", err)
	}
	if lic != nil && !lic.Allowed {
		return fmt.Errorf("门店授权无效: %s", lic.Reason)
	}
	return nil
}

// licenseGate blocks money-moving endpoints when the store license is invalid.
// Standalone mode (no -server-id, so no IDC reporting) reports a nil license and is not gated.
func licenseGate(license func() *protocol.LicenseCheckResult, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if lic := license(); lic != nil && !lic.Allowed {
			httpx.WriteJSON(w, http.StatusForbidden, map[string]any{"error": "门店授权无效：" + lic.Reason})
			return
		}
		next(w, r)
	}
}

// proxyRequest forwards a cashier request to a local module, preserving method,
// query string and JSON body. All local HTTP clients disable the system proxy.
func proxyRequest(w http.ResponseWriter, r *http.Request, target string, client *http.Client) {
	if r.URL.RawQuery != "" {
		if strings.Contains(target, "?") {
			target += "&" + r.URL.RawQuery
		} else {
			target += "?" + r.URL.RawQuery
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	resp, err := client.Do(req)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (f *forwarder) post(url string, body any, label string) {
	go func() {
		b, err := json.Marshal(body)
		if err != nil {
			return
		}
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := f.client.Do(req)
		if err != nil {
			log.Printf("转发%s失败: %v", label, err)
			return
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			log.Printf("转发%s返回 HTTP %d", label, resp.StatusCode)
		}
	}()
}

// statsHTTP is the HTTP client for querying local modules (no system proxy, short timeout).
var statsHTTP = httpclient.NoProxy(3 * time.Second)

// fetchJSONMap GETs an endpoint that returns a JSON object.
func fetchJSONMap(url string) (map[string]any, error) {
	resp, err := statsHTTP.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s HTTP %d", url, resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func anyFloat(m map[string]any, key string) float64 {
	if v, ok := m[key].(float64); ok {
		return v
	}
	return 0
}

func anyInt(m map[string]any, key string) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	return 0
}

// collectDailyStats aggregates today's operational data: cashier (cashierd) + seat count (clientmgr).
// Any unavailable module degrades to 0 without blocking the report.
func collectDailyStats(cashierURL, clientmgrURL string) *protocol.StoreDailyStats {
	date := time.Now().Format("2006-01-02")
	s := &protocol.StoreDailyStats{Date: date}
	if m, err := fetchJSONMap(cashierURL + "/api/stats/daily?date=" + date); err == nil {
		s.Sessions = anyInt(m, "sessions")
		s.Revenue = anyFloat(m, "revenue")
		s.SeatHours = anyFloat(m, "seat_hours")
	} else {
		log.Printf("[stats] 计费日报不可用: %v", err)
	}
	if machines, err := statsHTTP.Get(clientmgrURL + "/api/machines"); err == nil {
		var list []map[string]any
		if json.NewDecoder(machines.Body).Decode(&list) == nil {
			s.Seats = len(list)
		}
		machines.Body.Close()
	}
	// Skip reporting for shops with no data all day (avoid flooding with empty data).
	if s.Sessions == 0 && s.Revenue == 0 && s.ShopRevenue == 0 && s.NewMembers == 0 && s.ActiveMembers == 0 {
		return nil
	}
	return s
}
