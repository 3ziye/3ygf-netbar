//go:build wails

package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:renderer all:icons assets/tray.png
var uiFiles embed.FS

const clientAppURL = "http://wails.localhost/"

type clientUI struct {
	cfg          clientConfig
	app          *application.App
	window       *application.WebviewWindow
	httpClient   *http.Client
	mu           sync.Mutex
	badTokens    map[string]struct{}
	uiConfig     map[string]any
	uiConfigPath string
	tray         *application.SystemTray
	trayMenu     *application.Menu
	trayAccount  *application.MenuItem
	trayBalance  *application.MenuItem
	trayTime     *application.MenuItem
	quitting     bool
}

type bridgeRequest struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Action string         `json:"action"`
	Body   any            `json:"body"`
	Patch  map[string]any `json:"patch"`
	URL    string         `json:"url"`
	Ticket string         `json:"ticket"`
	Scene  string         `json:"scene"`
	EndRef string         `json:"end_ref"`
	Info   trayInfo       `json:"info"`
}

type trayInfo struct {
	Balance string `json:"balance"`
	Time    string `json:"time"`
	Low     bool   `json:"low"`
	Account string `json:"account"`
}

func main() {
	executable, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	workingDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("resolve working directory: %v", err)
	}
	cfg, err := loadClientConfig(os.Args[1:], os.Getenv, executable, workingDir)
	if err != nil {
		log.Fatal(err)
	}

	ui := &clientUI{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 2 * time.Second},
		badTokens:  make(map[string]struct{}),
	}
	ui.setupLogging(executable, workingDir)
	ui.loadUIConfig(executable)

	assets, err := clientAssets()
	if err != nil {
		log.Fatalf("load embedded UI assets: %v", err)
	}
	icon, err := uiFiles.ReadFile("icons/favicon-128x128.png")
	if err != nil {
		log.Fatalf("load app icon: %v", err)
	}
	trayIcon, err := uiFiles.ReadFile("icons/favicon-32x32.png")
	if err != nil {
		log.Fatalf("load tray icon: %v", err)
	}
	browserArgs := []string{}
	if cfg.RemotePort != "" {
		browserArgs = append(browserArgs, "--remote-debugging-port="+cfg.RemotePort)
	}
	ui.app = application.New(application.Options{
		Name:        "c-ui",
		Description: "三叶芽 · 顾客客户端",
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: ui.assetHandler(assets)},
		Windows:     application.WindowsOptions{AdditionalBrowserArgs: browserArgs},
	})
	ui.window = ui.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "client",
		Title:                      "三叶芽 · 顾客客户端",
		Width:                      cfg.Width,
		Height:                     cfg.Height,
		MinWidth:                   960,
		MinHeight:                  540,
		Frameless:                  true,
		BackgroundColour:           application.NewRGB(7, 11, 22),
		URL:                        "/",
		DevToolsEnabled:            cfg.Debug,
		OpenInspectorOnStartup:     cfg.Debug,
		DefaultContextMenuDisabled: true,
	})
	ui.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		ui.mu.Lock()
		quitting := ui.quitting
		ui.mu.Unlock()
		if !quitting && cfg.Snapshot == "" {
			event.Cancel()
			ui.window.Hide()
		}
	})
	ui.createTray(trayIcon)
	if err := ui.app.Run(); err != nil {
		log.Fatalf("run client UI: %v", err)
	}
}

func clientAssets() (http.Handler, error) {
	renderer, err := fs.Sub(uiFiles, "renderer")
	if err != nil {
		return nil, err
	}
	icons, err := fs.Sub(uiFiles, "icons")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.FS(icons))))
	mux.Handle("/", http.FileServer(http.FS(renderer)))
	return mux, nil
}

func (ui *clientUI) assetHandler(assets http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_bridge/", ui.handleBridge)
	mux.Handle("/", assets)
	return mux
}

func (ui *clientUI) handleBridge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/_bridge/")
	var request bridgeRequest
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&request); err != nil && err != io.EOF {
			writeJSON(w, map[string]any{"ok": false, "error": "invalid bridge request"})
			return
		}
	}
	switch action {
	case "config":
		writeJSON(w, ui.config())
	case "api":
		writeJSON(w, ui.apiCall(request.Method, request.Path, request.Body))
	case "ui-config-set":
		result, err := ui.saveUIConfig(request.Patch)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "config": result})
	case "qr":
		writeJSON(w, ui.qr(request))
	case "open-external":
		writeJSON(w, ui.openExternal(request.URL))
	case "tray-update":
		ui.updateTray(request.Info)
		writeJSON(w, map[string]any{"ok": true})
	case "snapshot-ready":
		if ui.cfg.Snapshot != "" {
			log.Print("SNAPSHOT_READY")
			time.AfterFunc(20*time.Second, ui.app.Quit)
		}
		writeJSON(w, map[string]any{"ok": true})
	case "win":
		writeJSON(w, ui.windowAction(request.Action))
	default:
		http.NotFound(w, r)
	}
}

func (ui *clientUI) config() map[string]any {
	ui.mu.Lock()
	uiConfig := make(map[string]any, len(ui.uiConfig))
	for key, value := range ui.uiConfig {
		uiConfig[key] = value
	}
	ui.mu.Unlock()
	return map[string]any{
		"base":         ui.cfg.Base,
		"portal":       ui.cfg.Portal,
		"lang":         ui.cfg.Lang,
		"sidebar":      ui.cfg.Sidebar,
		"detail":       ui.cfg.Detail,
		"snapshot":     ui.cfg.Snapshot,
		"uiConfig":     uiConfig,
		"uiConfigPath": ui.uiConfigPath,
	}
}

func (ui *clientUI) apiCall(method, apiPath string, body any) map[string]any {
	if !strings.HasPrefix(apiPath, "/") || strings.Contains(apiPath, "..") {
		return map[string]any{"ok": false, "status": 0, "error": "非法 API 路径"}
	}
	method = strings.ToUpper(method)
	if method == "" {
		method = http.MethodGet
	}
	token := ui.readToken()
	if token == "" {
		return map[string]any{"ok": false, "status": 0, "error": "守护服务未就绪（找不到 c-guardian.token），请先启动 c-guardian"}
	}
	result := ui.request(ui.cfg.Base, method, apiPath, body, token)
	if status, _ := result["status"].(int); status == http.StatusUnauthorized {
		ui.mu.Lock()
		ui.badTokens[token] = struct{}{}
		ui.mu.Unlock()
		if next := ui.readToken(); next != "" {
			result = ui.request(ui.cfg.Base, method, apiPath, body, next)
		}
	}
	return result
}

func (ui *clientUI) request(base, method, requestPath string, body any, token string) map[string]any {
	target, err := url.Parse(strings.TrimRight(base, "/") + requestPath)
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": "URL 无效: " + err.Error()}
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return map[string]any{"ok": false, "status": 0, "error": "请求体序列化失败: " + err.Error()}
		}
		payload = bytes.NewReader(encoded)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target.String(), payload)
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-NetBar-Token", token)
	resp, err := ui.httpClient.Do(req)
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": err.Error()}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return map[string]any{"ok": false, "status": resp.StatusCode, "error": err.Error()}
	}
	var decoded any = map[string]any{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &decoded); err != nil {
			return map[string]any{"ok": false, "status": resp.StatusCode, "error": "响应 JSON 无效: " + err.Error()}
		}
	}
	result := map[string]any{"ok": resp.StatusCode >= 200 && resp.StatusCode < 300, "status": resp.StatusCode, "data": decoded}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message, code := "", ""
		if fields, ok := decoded.(map[string]any); ok {
			if value, ok := fields["error"].(string); ok {
				message = value
			} else if value, ok := fields["message"].(string); ok {
				message = value
			}
			if value, ok := fields["code"].(string); ok {
				code = value
				result["code"] = code
			}
		}
		if code != "" {
			result["error"] = fmt.Sprintf("[%s] HTTP %d%s", code, resp.StatusCode, withMessage(message))
		} else {
			result["error"] = fmt.Sprintf("HTTP %d%s", resp.StatusCode, withMessage(message))
		}
	}
	return result
}

func withMessage(message string) string {
	if message == "" {
		return ""
	}
	return ": " + message
}

func (ui *clientUI) qr(request bridgeRequest) map[string]any {
	switch request.Action {
	case "create":
		scene := request.Scene
		if scene == "" {
			scene = "mobile_entry"
		}
		endRef := request.EndRef
		if endRef == "" {
			endRef = "client"
		}
		return ui.request(ui.cfg.Portal, http.MethodPost, "/api/auth/qr/console", map[string]string{"scene": scene, "end_ref": endRef}, "")
	case "poll":
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(request.Ticket) {
			return map[string]any{"ok": false, "error": "票据无效"}
		}
		return ui.request(ui.cfg.Portal, http.MethodGet, "/api/auth/qr/challenges/"+url.PathEscape(request.Ticket), nil, "")
	default:
		return map[string]any{"ok": false, "error": "未知二维码操作"}
	}
}

func (ui *clientUI) openExternal(rawURL string) map[string]any {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return map[string]any{"ok": false, "error": "仅允许 http/https 链接"}
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", parsed.String())
	case "darwin":
		command = exec.Command("open", parsed.String())
	default:
		command = exec.Command("xdg-open", parsed.String())
	}
	if err := command.Start(); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true}
}

func (ui *clientUI) windowAction(action string) map[string]any {
	switch action {
	case "minimize":
		ui.window.Minimise()
	case "maximize":
		if ui.window.IsMaximised() {
			ui.window.UnMaximise()
		} else {
			ui.window.Maximise()
		}
		return map[string]any{"ok": true, "maximized": ui.window.IsMaximised()}
	case "close", "hide":
		ui.window.Hide()
	case "state":
		return map[string]any{"ok": true, "maximized": ui.window.IsMaximised()}
	case "fullscreen":
		ui.window.Fullscreen()
		return map[string]any{"ok": true, "fullscreen": true}
	case "unfullscreen":
		ui.window.UnFullscreen()
		return map[string]any{"ok": true, "fullscreen": false}
	case "devtools":
		return map[string]any{"ok": false, "error": "请使用 --debug 启用开发者工具"}
	default:
		return map[string]any{"ok": false, "error": "未知窗口操作: " + action}
	}
	return map[string]any{"ok": true}
}

func (ui *clientUI) tokenCandidates() []string {
	candidates := make([]string, 0, 6)
	if ui.cfg.TokenFile != "" {
		path := ui.cfg.TokenFile
		if !filepath.IsAbs(path) {
			if cwd, err := os.Getwd(); err == nil {
				path = filepath.Join(cwd, path)
			}
		}
		candidates = append(candidates, path)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "data", "c-guardian.token"))
	}
	executable, err := os.Executable()
	if err == nil {
		appDir := filepath.Dir(executable)
		candidates = append(candidates,
			filepath.Join(appDir, "..", "output", "data", "c-guardian.token"),
			filepath.Join(appDir, "data", "c-guardian.token"),
		)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		candidates = append(candidates, filepath.Join(appData, "netbar", "c-guardian.token"))
	}
	if home := os.Getenv("HOME"); home != "" {
		candidates = append(candidates, filepath.Join(home, ".config", "netbar", "c-guardian.token"))
	}
	return candidates
}

func (ui *clientUI) readToken() string {
	for _, path := range ui.tokenCandidates() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		token := strings.TrimSpace(string(data))
		if token == "" {
			continue
		}
		ui.mu.Lock()
		_, bad := ui.badTokens[token]
		ui.mu.Unlock()
		if !bad {
			return token
		}
	}
	return ""
}

func (ui *clientUI) setupLogging(executable, workingDir string) {
	if ui.cfg.LogFile == "" {
		return
	}
	path := ui.cfg.LogFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(workingDir, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		log.Printf("create log directory: %v", err)
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Printf("open UI log: %v", err)
		return
	}
	log.SetOutput(io.MultiWriter(os.Stdout, file))
	_ = executable
}

func (ui *clientUI) loadUIConfig(executable string) {
	baseDir := filepath.Dir(executable)
	if appData := os.Getenv("APPDATA"); appData != "" {
		baseDir = appData
	} else if baseDir == "" {
		baseDir = "."
	}
	ui.uiConfigPath = filepath.Join(baseDir, "netbar", "ui-config.json")
	ui.uiConfig = make(map[string]any)
	data, err := os.ReadFile(ui.uiConfigPath)
	if err == nil {
		if err := json.Unmarshal(data, &ui.uiConfig); err != nil {
			log.Printf("ui-config 解析失败: %v", err)
		}
	} else if !os.IsNotExist(err) {
		log.Printf("ui-config 读取失败: %v", err)
	}
}

func (ui *clientUI) saveUIConfig(patch map[string]any) (map[string]any, error) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	next := make(map[string]any, len(ui.uiConfig)+len(patch))
	for key, value := range ui.uiConfig {
		next[key] = value
	}
	for key, value := range patch {
		next[key] = value
	}
	if err := os.MkdirAll(filepath.Dir(ui.uiConfigPath), 0755); err != nil {
		return nil, fmt.Errorf("create ui-config directory: %w", err)
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode ui-config: %w", err)
	}
	if err := os.WriteFile(ui.uiConfigPath, data, 0600); err != nil {
		return nil, fmt.Errorf("write ui-config: %w", err)
	}
	ui.uiConfig = next
	return next, nil
}

func (ui *clientUI) createTray(icon []byte) {
	menu := ui.app.NewMenu()
	ui.trayAccount = menu.Add("会员：未登录").SetEnabled(false)
	ui.trayBalance = menu.Add("余额：¥--.--").SetEnabled(false)
	ui.trayTime = menu.Add("剩余时长：--:--").SetEnabled(false)
	menu.AddSeparator()
	menu.Add("显示主界面").OnClick(func(*application.Context) {
		ui.window.Show().Focus()
	})
	menu.Add("退出").OnClick(func(*application.Context) {
		ui.mu.Lock()
		ui.quitting = true
		ui.mu.Unlock()
		ui.app.Quit()
	})
	ui.trayMenu = menu
	ui.tray = ui.app.SystemTray.New()
	ui.tray.SetIcon(icon)
	ui.tray.SetTooltip("三叶芽 · 顾客客户端")
	ui.tray.SetMenu(menu)
	ui.tray.OnClick(func() {})
	ui.tray.OnDoubleClick(func() { ui.window.Show().Focus() })
	ui.tray.OnRightClick(ui.tray.ShowMenu)
}

func (ui *clientUI) updateTray(info trayInfo) {
	if ui.trayAccount == nil {
		return
	}
	account := info.Account
	if account == "" {
		account = "未登录"
	}
	balance := info.Balance
	if balance == "" {
		balance = "¥--.--"
	}
	remaining := info.Time
	if remaining == "" {
		remaining = "--:--"
	}
	ui.trayAccount.SetLabel("会员：" + account)
	ui.trayBalance.SetLabel("余额：" + balance)
	ui.trayTime.SetLabel("剩余时长：" + remaining)
	ui.trayMenu.Update()
	ui.tray.SetTooltip("余额 " + balance + " · 剩余 " + remaining)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode bridge response: %v", err)
	}
}
