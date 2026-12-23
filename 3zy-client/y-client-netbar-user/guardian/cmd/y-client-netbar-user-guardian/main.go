// y-client-netbar-user-guardian is the resident daemon on client machines: it exposes a local API to Godot and connects only to the store portal upstream.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"netbar-common/config"
	"netbar-common/httpx"
	guardianver "y-client-netbar-user-guardian"
	"y-client-netbar-user-guardian/internal/agent"
	"y-client-netbar-user-guardian/internal/protocol"
	"y-client-netbar-user-guardian/internal/watchdog"
	"y-client-netbar-user-guardian/internal/winsvc"
)

type guardianConfig struct {
	Addr             string          `json:"addr"`
	Portal           string          `json:"portal"`
	MachineID        string          `json:"machine-id"`
	TokenFile        string          `json:"token-file"`
	Data             string          `json:"data"`
	GamesRoot        string          `json:"games-root"`
	AppsRoot         string          `json:"apps-root"`
	Watchdog         bool            `json:"watchdog"`
	WatchInterval    config.Duration `json:"watch-interval"`
	WatchMaxRestarts int             `json:"watch-max-restarts"`
	WatchWindow      config.Duration `json:"watch-window"`
	WatchUI          string          `json:"watch-ui"`
	WatchUIDir       string          `json:"watch-ui-dir"`
	WatchPatcher      string          `json:"watch-patcher"`
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 y-client-netbar-user-guardian.json）")
	svcMode := flag.String("service", "", "Windows 服务控制：install / uninstall / start / stop / run（run 由系统服务管理器调用，勿手动执行）")
	flag.Parse()
	cfg := guardianConfig{
		Addr: "127.0.0.1:19100", Portal: "http://127.0.0.1:19001", Watchdog: true,
		WatchInterval: config.Duration(5 * time.Second), WatchMaxRestarts: 5, WatchWindow: config.Duration(10 * time.Minute),
	}
	if err := config.Load(*configPath, "y-client-netbar-user-guardian.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if cfg.TokenFile == "" {
		cfg.TokenFile = defaultTokenFile()
	}

	// 客户机以机器名为唯一 id；仅当配置显式指定机位号时覆盖。
	mid := strings.TrimSpace(cfg.MachineID)
	if mid == "" {
		if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
			mid = strings.TrimSpace(h)
		} else {
			mid = "A01"
		}
	}

	o := options{
		addr: cfg.Addr, portal: cfg.Portal, machineID: mid, tokenFile: cfg.TokenFile,
		dataDir: cfg.Data, gamesRoot: cfg.GamesRoot, appsRoot: cfg.AppsRoot, version: guardianver.Version,
		watchdogOn: cfg.Watchdog, watchInterval: time.Duration(cfg.WatchInterval),
		watchMaxRestarts: cfg.WatchMaxRestarts, watchWindow: time.Duration(cfg.WatchWindow),
		watchUI: cfg.WatchUI, watchPatcher: cfg.WatchPatcher, watchUIDir: cfg.WatchUIDir,
	}

	exePath := ""
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exePath = exe
		exeDir = filepath.Dir(exe)
	}

	switch strings.ToLower(strings.TrimSpace(*svcMode)) {
	case "install":
		if exePath == "" {
			log.Fatal("无法确定程序路径，安装服务失败")
		}
		if err := winsvc.Install(exePath); err != nil {
			log.Fatalf("安装服务失败: %v", err)
		}
		log.Printf("服务 %s 安装成功（开机自启、失败自动重启）。启动: y-client-netbar-user-guardian.exe -service start", winsvc.ServiceName)
	case "uninstall":
		if err := winsvc.Remove(); err != nil {
			log.Fatalf("卸载服务失败: %v", err)
		}
		log.Printf("服务 %s 已卸载", winsvc.ServiceName)
	case "start":
		if err := winsvc.Start(); err != nil {
			log.Fatalf("启动服务失败: %v", err)
		}
		log.Printf("服务 %s 已启动", winsvc.ServiceName)
	case "stop":
		if err := winsvc.Stop(); err != nil {
			log.Fatalf("停止服务失败: %v", err)
		}
		log.Printf("服务 %s 已停止", winsvc.ServiceName)
	case "run":
		// Service manager entry point: switch the working dir to the exe folder (SCM defaults to System32)
		// so relative paths in the config (data/, token file) resolve against the deployment directory; redirect logs to a file.
		if exeDir != "" {
			_ = os.Chdir(exeDir)
			initServiceLog(exeDir)
		}
		if err := winsvc.Run(func(ctx context.Context) error { return runServer(ctx, o, true) }); err != nil {
			log.Printf("服务退出: %v", err)
			os.Exit(1) // non-zero exit code triggers SCM auto-restart on failure
		}
	default:
		// Foreground mode (for debugging/development): exit on Ctrl+C.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runServer(ctx, o, false); err != nil {
			log.Fatal(err)
		}
	}
}

// options holds startup parameters resolved from CLI flags and the config file.
type options struct {
	addr, portal, machineID, tokenFile string
	dataDir, gamesRoot, appsRoot       string
	watchdogOn                         bool
	watchInterval                      time.Duration
	watchMaxRestarts                   int
	watchWindow                        time.Duration
	watchUI, watchPatcher              string
	watchUIDir                         string
	version                            string
}

// runServer assembles and runs the daemon: local API + event loop + watchdog.
// inService=true means running as a Windows service (session 0); GUI apps are launched through the user's desktop session.
// On error, service mode exits with a non-zero code to trigger SCM auto-restart.
func runServer(ctx context.Context, o options, inService bool) error {
	if !strings.HasPrefix(o.addr, "127.0.0.1:") && !strings.HasPrefix(o.addr, "localhost:") {
		return fmt.Errorf("守护服务只允许绑定 127.0.0.1，拒绝监听外部网卡")
	}
	token, err := loadOrCreateToken(o.tokenFile)
	if err != nil {
		return fmt.Errorf("读取本地 token 失败: %w", err)
	}
	a := agent.New(o.portal, o.machineID, o.dataDir, o.gamesRoot, o.appsRoot)
	a.SetVersion(o.version)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.Run(ctx)

	// Watchdog: relaunch the UI on the user's desktop if killed, restart the patcher if killed, and lock the machine locally on too many restarts.
	var wd *watchdog.Watchdog
	if o.watchdogOn {
		wd = watchdog.New(o.watchInterval, o.watchMaxRestarts, o.watchWindow)
		wd.OnGiveUp(func(t watchdog.Target, reason string) {
			a.SetLocked(fmt.Sprintf("看门狗：%s %s", t.Name, reason))
		})
		if exe, err := os.Executable(); err == nil {
			dir := filepath.Dir(exe)
			uiPath := o.watchUI
			uiDir := o.watchUIDir
			if uiPath == "" {
				// 便携版界面 y-client-netbar-user-ui.exe 与 y-client-netbar-user-guardian.exe 同目录（dist/client 绿色版布局）
				uiPath = filepath.Join(dir, "y-client-netbar-user-ui.exe")
			}
			if _, err := os.Stat(uiPath); err == nil {
				if uiDir == "" {
					uiDir = dir
				}
				wd.Add(watchdog.Target{Name: "y-client-netbar-user-ui", Exe: uiPath, Dir: uiDir, GUI: true})
			}
			patchPath := o.watchPatcher
			if patchPath == "" {
				patchPath = filepath.Join(dir, "y-client-netbar-user-patcher.exe")
			}
			if _, err := os.Stat(patchPath); err == nil {
				wd.Add(watchdog.Target{Name: "patcher", Exe: patchPath, Dir: dir})
			}
		}
		wd.SetSessionLaunch(inService)
		go wd.Run(ctx)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, a.Health())
	})
	mux.HandleFunc("GET /api/bootstrap", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		if lang == "" {
			lang = "zh-CN"
		}
		body, err := a.Bootstrap(lang)
		if err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	mux.HandleFunc("POST /api/session/login", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.LoginRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
			fail(w, http.StatusBadRequest, err)
			return
		}
		session, err := a.Login(req)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, session)
	}))
	mux.HandleFunc("GET /api/session", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, a.Session())
	}))
	mux.HandleFunc("POST /api/session/logout", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		session, err := a.Logout()
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, session)
	}))
	mux.HandleFunc("POST /api/heartbeat", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		if err := a.Heartbeat(); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	mux.HandleFunc("POST /api/games/launch", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.LaunchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		result, err := a.Launch(req.GameID)
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	}))
	// Menu endpoints: games and common software share one entry table; an entry can be a local program or a web URL.
	mux.HandleFunc("GET /api/menu", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"menu": a.Menu()})
	}))
	mux.HandleFunc("POST /api/menu/launch", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			EntryID string `json:"entry_id"`
			GameID  string `json:"game_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		id := req.EntryID
		if id == "" {
			id = req.GameID
		}
		result, err := a.LaunchMenu(id)
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	}))
	// Recommended terms / ad links from the layout config: any http(s) URL is session-checked and handed to the default browser.
	mux.HandleFunc("POST /api/open-url", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		result, err := a.OpenURL(req.URL)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": result.OK, "message": result.Message})
	}))
	mux.HandleFunc("GET /api/processes", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"processes": a.Processes()})
	}))
	mux.HandleFunc("GET /api/updates", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"tasks": a.Updates()})
	}))
	mux.HandleFunc("GET /api/commands", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"commands": a.Commands()})
	}))
	mux.HandleFunc("POST /api/commands/{id}/ack", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		if err := a.Ack(r.PathValue("id")); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	mux.HandleFunc("POST /api/call", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if err := a.Call(req.Message); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	mux.HandleFunc("POST /api/orders", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProductID string `json:"product_id"`
			Quantity  int    `json:"quantity"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Quantity <= 0 {
			req.Quantity = 1
		}
		if err := a.Order(req.ProductID, req.Quantity); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	mux.HandleFunc("GET /api/queue", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": a.Queue()})
	}))
	// Billing alerts (low balance / low time), shown by the UI as a red banner.
	mux.HandleFunc("GET /api/alert", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		msg := a.Alert()
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"message": msg, "active": msg != ""})
	}))
	mux.HandleFunc("GET /api/files/{id}", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		body, contentType, err := a.File(r.PathValue("id"))
		if err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	// Watchdog status (for debugging): each target's running state, restart count, and whether it has been given up on.
	mux.HandleFunc("GET /api/watchdog", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		if wd == nil {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": true, "targets": wd.Status()})
	}))

	srv := &http.Server{Addr: o.addr, Handler: mux}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("y-client-netbar-user-guardian 已启动 %s，机位 %s，上游 %s，服务模式=%v", o.addr, o.machineID, o.portal, inService)
		log.Printf("ui请读取 token 文件: %s", o.tokenFile)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err // listen failure -> non-zero exit in service mode, triggering SCM restart
	case <-ctx.Done():
		shutdownCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	}
}

// initServiceLog: service mode has no console, so logs go to logs/y-client-netbar-user-guardian-service.log next to the exe.
func initServiceLog(exeDir string) {
	logDir := filepath.Join(exeDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logDir, "y-client-netbar-user-guardian-service.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
}

func withToken(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-NetBar-Token") != token {
			fail(w, http.StatusUnauthorized, fmt.Errorf("token 无效"))
			return
		}
		next(w, r)
	}
}

func fail(w http.ResponseWriter, code int, err error) {
	httpx.WriteJSON(w, code, protocol.APIError{Error: err.Error()})
}

func defaultTokenFile() string {
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "netbar", "guardian.token")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join("netbar", "guardian.token")
	}
	return filepath.Join(home, ".config", "netbar", "guardian.token")
}

func loadOrCreateToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if token := strings.TrimSpace(string(data)); token != "" {
			return token, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		return "", err
	}
	return token, nil
}
