// guardiand is the resident daemon on client machines: it exposes a local API to Godot and connects only to the store portal upstream.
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

	"netbar-guardian/internal/agent"
	"netbar-guardian/internal/protocol"
	"netbar-guardian/internal/watchdog"
	"netbar-guardian/internal/winsvc"
)

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 guardiand.json；配置文件只对未在命令行显式给出的参数生效）")
	addr := flag.String("addr", "127.0.0.1:19100", "本地监听地址（必须为本机回环）")
	portal := flag.String("portal", "http://127.0.0.1:19001", "门店portal地址")
	machineID := flag.String("machine-id", "A01", "本机机位号")
	tokenFile := flag.String("token-file", defaultTokenFile(), "本地 token 文件路径")
	dataDir := flag.String("data", "", "状态持久化目录（会话与事件队列落盘；留空则不持久化）")
	gamesRoot := flag.String("games-root", "", "游戏本机安装根目录（留空则只做白名单校验，不拉起进程）")
	appsRoot := flag.String("apps-root", "", "常用软件本机安装根目录（留空则常用软件只做白名单校验）")
	svcMode := flag.String("service", "", "Windows 服务控制：install / uninstall / start / stop / run（run 由系统服务管理器调用，勿手动执行）")
	watchdogOn := flag.Bool("watchdog", true, "看门狗：守护ui与patcher（不在运行自动拉起，重启超限触发本地锁机）")
	watchInterval := flag.Duration("watch-interval", 5*time.Second, "看门狗检查间隔")
	watchMaxRestarts := flag.Int("watch-max-restarts", 5, "看门狗时间窗内最大重启次数，超过触发本地锁机并停止守护该程序")
	watchWindow := flag.Duration("watch-window", 10*time.Minute, "看门狗重启计数时间窗")
	watchNetBarUI := flag.String("watch-netbarui", "", "被守护的ui路径（留空取程序同目录 NetBarUI.exe；文件不存在则不守护）")
	watchPatchd := flag.String("watch-patchd", "", "被守护的patcher路径（留空取程序同目录 patchd.exe；文件不存在则不守护）")
	flag.Parse()
	loadConfig(*configPath, "guardiand.json")

	o := options{
		addr: *addr, portal: *portal, machineID: *machineID, tokenFile: *tokenFile,
		dataDir: *dataDir, gamesRoot: *gamesRoot, appsRoot: *appsRoot,
		watchdogOn: *watchdogOn, watchInterval: *watchInterval,
		watchMaxRestarts: *watchMaxRestarts, watchWindow: *watchWindow,
		watchNetBarUI: *watchNetBarUI, watchPatchd: *watchPatchd,
	}

	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}

	switch strings.ToLower(strings.TrimSpace(*svcMode)) {
	case "install":
		if exeDir == "" {
			log.Fatal("无法确定程序路径，安装服务失败")
		}
		if err := winsvc.Install(filepath.Join(exeDir, "guardiand.exe")); err != nil {
			log.Fatalf("安装服务失败: %v", err)
		}
		log.Printf("服务 %s 安装成功（开机自启、失败自动重启）。启动: guardiand.exe -service start", winsvc.ServiceName)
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
	watchNetBarUI, watchPatchd         string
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.Run(ctx)

	// Watchdog: relaunch the UI on the user's desktop if killed, restart patchd if killed, and lock the machine locally on too many restarts.
	var wd *watchdog.Watchdog
	if o.watchdogOn {
		wd = watchdog.New(o.watchInterval, o.watchMaxRestarts, o.watchWindow)
		wd.OnGiveUp(func(t watchdog.Target, reason string) {
			a.SetLocked(fmt.Sprintf("看门狗：%s %s", t.Name, reason))
		})
		if exe, err := os.Executable(); err == nil {
			dir := filepath.Dir(exe)
			uiPath := o.watchNetBarUI
			if uiPath == "" {
				uiPath = filepath.Join(dir, "NetBarUI.exe")
			}
			if _, err := os.Stat(uiPath); err == nil {
				wd.Add(watchdog.Target{Name: "NetBarUI", Exe: uiPath, Dir: dir, GUI: true})
			}
			patchPath := o.watchPatchd
			if patchPath == "" {
				patchPath = filepath.Join(dir, "patchd.exe")
			}
			if _, err := os.Stat(patchPath); err == nil {
				wd.Add(watchdog.Target{Name: "patchd", Exe: patchPath, Dir: dir})
			}
		}
		wd.SetSessionLaunch(inService)
		go wd.Run(ctx)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.Health())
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
		writeJSON(w, http.StatusOK, session)
	}))
	mux.HandleFunc("GET /api/session", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.Session())
	}))
	mux.HandleFunc("POST /api/session/logout", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		session, err := a.Logout()
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, session)
	}))
	mux.HandleFunc("POST /api/heartbeat", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		if err := a.Heartbeat(); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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
		writeJSON(w, http.StatusOK, result)
	}))
	// Menu endpoints: games and common software share one entry table; an entry can be a local program or a web URL.
	mux.HandleFunc("GET /api/menu", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"menu": a.Menu()})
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
		writeJSON(w, http.StatusOK, result)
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": result.OK, "message": result.Message})
	}))
	mux.HandleFunc("GET /api/processes", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"processes": a.Processes()})
	}))
	mux.HandleFunc("GET /api/updates", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"tasks": a.Updates()})
	}))
	mux.HandleFunc("GET /api/commands", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"commands": a.Commands()})
	}))
	mux.HandleFunc("POST /api/commands/{id}/ack", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		if err := a.Ack(r.PathValue("id")); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	mux.HandleFunc("GET /api/queue", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"events": a.Queue()})
	}))
	// Billing alerts (low balance / low time), shown by the UI as a red banner.
	mux.HandleFunc("GET /api/alert", withToken(token, func(w http.ResponseWriter, r *http.Request) {
		msg := a.Alert()
		writeJSON(w, http.StatusOK, map[string]any{"message": msg, "active": msg != ""})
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
			writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "targets": wd.Status()})
	}))

	srv := &http.Server{Addr: o.addr, Handler: mux}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("guardiand 已启动 %s，机位 %s，上游 %s，服务模式=%v", o.addr, o.machineID, o.portal, inService)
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

// initServiceLog: service mode has no console, so logs go to logs/guardiand-service.log next to the exe.
func initServiceLog(exeDir string) {
	logDir := filepath.Join(exeDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logDir, "guardiand-service.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, protocol.APIError{Error: err.Error()})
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

// loadConfig reads a JSON config file and applies entries to the matching CLI flags.
// Priority: explicit CLI args > config file > flag defaults.
// An empty path uses defaultName next to the exe; a missing file is silently skipped (works out of the box).
// Relative paths in the config resolve against the startup working directory.
func loadConfig(path, defaultName string) {
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		path = filepath.Join(filepath.Dir(exe), defaultName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("读取配置文件 %s 失败: %v", path, err)
		}
		return
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		log.Printf("配置文件 %s 格式错误（应为 JSON 对象）: %v", path, err)
		return
	}
	explicit := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	applied := 0
	for k, v := range m {
		if explicit[k] {
			continue // explicitly set on the CLI; don't override
		}
		f := flag.Lookup(k)
		if f == nil {
			log.Printf("配置文件包含未知配置项 %q，已忽略", k)
			continue
		}
		s := ""
		switch t := v.(type) {
		case string:
			s = t
		case bool:
			s = fmt.Sprintf("%t", t)
		case float64:
			s = fmt.Sprintf("%v", t)
		default:
			b, _ := json.Marshal(v)
			s = string(b)
		}
		if err := flag.Set(k, s); err != nil {
			log.Printf("配置项 %s 设置失败: %v", k, err)
			continue
		}
		applied++
	}
	log.Printf("已加载配置文件 %s（生效 %d 项）", path, applied)
}
