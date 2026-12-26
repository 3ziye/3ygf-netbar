//go:build wails

package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"portal-ui/internal/backend"
)

//go:embed all:renderer all:icons
var uiFiles embed.FS

type dashboardUI struct {
	cfg         dashboardConfig
	app         *application.App
	window      *application.WebviewWindow
	httpClient  *http.Client
	mu          sync.RWMutex
	snapshot    map[string]any
	tray        *application.SystemTray
	trayMenu    *application.Menu
	statusItems []*application.MenuItem
	quitting    bool
	capturesMu  sync.Mutex
	captures    map[string]chan captureResult
	nextCapture atomic.Uint64
	ready       chan struct{}
	readyOnce   sync.Once
}

type captureResult struct {
	data []byte
	err  error
}

type dashboardRequest struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Action string `json:"action"`
	GameID string `json:"gameID"`
	Target string `json:"target"`
	URL    string `json:"url"`
	Body   any    `json:"body"`
}

type requestResult struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status"`
	Data   any    `json:"data"`
	Error  string `json:"error"`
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
	cfg, err := loadDashboardConfig(os.Args[1:], executable, workingDir)
	if err != nil {
		log.Fatal(err)
	}
	// 截图 / GIF 导出模式只启动看板，避免与已运行的门户中心争用监听端口。
	if cfg.Snapshot == "" && cfg.ExportGIF == "" {
		go func() {
			if err := backend.Start(Version); err != nil {
				log.Printf("门户中心停止: %v", err)
			}
		}()
	}
	assets, err := dashboardAssets()
	if err != nil {
		log.Fatalf("load embedded dashboard assets: %v", err)
	}
	icon, err := uiFiles.ReadFile("icons/favicon-128x128.png")
	if err != nil {
		log.Fatalf("load dashboard icon: %v", err)
	}
	trayIcon, err := uiFiles.ReadFile("icons/favicon-32x32.png")
	if err != nil {
		log.Fatalf("load dashboard tray icon: %v", err)
	}
	browserArgs := []string{}
	if cfg.RemotePort != "" {
		browserArgs = append(browserArgs, "--remote-debugging-port="+cfg.RemotePort)
	}

	ui := &dashboardUI{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: time.Duration(cfg.Timeout) * time.Millisecond},
		captures:   make(map[string]chan captureResult),
		ready:      make(chan struct{}),
	}
	ui.app = application.New(application.Options{
		Name:        "portal-ui",
		Description: "三叶芽 · 服务端看板",
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: ui.assetHandler(assets)},
		Windows:     application.WindowsOptions{AdditionalBrowserArgs: browserArgs},
	})
	ui.window = ui.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "dashboard",
		Title:                      "三叶芽 · 服务端看板",
		Width:                      cfg.Width,
		Height:                     cfg.Height,
		MinWidth:                   900,
		MinHeight:                  560,
		Frameless:                  true,
		BackgroundColour:           application.NewRGB(244, 247, 251),
		URL:                        "/",
		DevToolsEnabled:            cfg.Debug,
		OpenInspectorOnStartup:     cfg.Debug,
		DefaultContextMenuDisabled: true,
	})
	ui.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		ui.mu.RLock()
		quitting := ui.quitting
		ui.mu.RUnlock()
		if !quitting && cfg.Snapshot == "" && cfg.ExportGIF == "" {
			event.Cancel()
			ui.window.Hide()
		}
	})
	ui.createTray(trayIcon)
	go ui.pollLoop()
	if cfg.Snapshot != "" {
		time.AfterFunc(30*time.Second, ui.app.Quit)
	}
	if cfg.ExportGIF != "" {
		go ui.exportGIFOnStartup()
	}
	if err := ui.app.Run(); err != nil {
		log.Fatalf("run dashboard UI: %v", err)
	}
}

func dashboardAssets() (http.Handler, error) {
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

func (ui *dashboardUI) assetHandler(assets http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_bridge/capture-result", ui.handleCaptureResult)
	mux.HandleFunc("/_bridge/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		action := strings.TrimPrefix(r.URL.Path, "/_bridge/")
		var request dashboardRequest
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&request); err != nil && err != io.EOF {
				writeJSON(w, map[string]any{"ok": false, "error": "invalid bridge request"})
				return
			}
		}
		ui.handleBridge(w, r, action, request)
	})
	mux.Handle("/", assets)
	return mux
}

func (ui *dashboardUI) handleBridge(w http.ResponseWriter, r *http.Request, action string, request dashboardRequest) {
	switch action {
	case "config":
		writeJSON(w, ui.config())
	case "translations":
		writeJSON(w, ui.translations())
	case "ready":
		ui.readyOnce.Do(func() { close(ui.ready) })
		writeJSON(w, map[string]any{"ok": true})
	case "snapshot":
		snapshot := ui.getSnapshot()
		if snapshot == nil {
			snapshot = ui.refresh()
		}
		writeJSON(w, snapshot)
	case "refresh":
		writeJSON(w, ui.refresh())
	case "api":
		writeJSON(w, ui.apiCall(request.Method, request.Path, request.Body))
	case "layer-retry":
		writeJSON(w, ui.retryLayer(request.GameID))
	case "open-path":
		writeJSON(w, ui.openPath(request.Target))
	case "open-external":
		writeJSON(w, openExternal(request.URL))
	case "win":
		writeJSON(w, ui.windowAction(request.Action))
	case "snapshot-ready":
		if ui.cfg.Snapshot != "" {
			log.Print("SNAPSHOT_READY")
		}
		writeJSON(w, map[string]any{"ok": true})
	case "topology-shot":
		writeJSON(w, ui.captureToFile("png"))
	case "topology-gif":
		writeJSON(w, ui.captureToFile("gif"))
	default:
		http.NotFound(w, r)
	}
}

func (ui *dashboardUI) config() map[string]any {
	return map[string]any{
		"view":      ui.cfg.View,
		"bigscreen": ui.cfg.Bigscreen,
		"gamesAll":  ui.cfg.GamesAll,
		"snapshot":  ui.cfg.Snapshot,
		"interval":  max(ui.cfg.Interval, 500),
		"gifFrames": max(ui.cfg.GifFrames, 8),
		"gifEvery":  max(ui.cfg.GifEvery, 40),
		"gifWidth":  ui.cfg.GifWidth,
		"gifColors": ui.cfg.GifColors,
		"endpoints": map[string]string{
			"portald": ui.cfg.Portald, "clientmgr": ui.cfg.Clientmgr, "layer3d": ui.cfg.Layer3d,
		},
	}
}

func (ui *dashboardUI) pollLoop() {
	ui.refresh()
	ticker := time.NewTicker(time.Duration(max(ui.cfg.Interval, 500)) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ui.app.Context().Done():
			return
		case <-ticker.C:
			ui.refresh()
		}
	}
}

func (ui *dashboardUI) refresh() map[string]any {
	type sourceResult struct {
		name   string
		result requestResult
	}
	requests := []struct {
		name string
		base string
		path string
	}{
		{"conns", ui.cfg.Portald, "/api/connections"},
		{"overview", ui.cfg.Portald, "/api/overview"},
		{"machines", ui.cfg.Clientmgr, "/api/machines"},
		{"layer", ui.cfg.Layer3d, "/health"},
	}
	results := make(chan sourceResult, len(requests))
	for _, source := range requests {
		source := source
		go func() {
			results <- sourceResult{name: source.name, result: ui.requestJSON(http.MethodGet, source.base, source.path, nil)}
		}()
	}
	snapshot := map[string]any{"updated_at": time.Now().Format(time.RFC3339Nano)}
	for range requests {
		source := <-results
		if source.result.OK {
			snapshot[source.name] = source.result.Data
			snapshot[source.name+"_err"] = ""
		} else {
			snapshot[source.name+"_err"] = source.result.Error
			switch source.name {
			case "machines":
				snapshot[source.name] = []any{}
			default:
				snapshot[source.name] = nil
			}
		}
	}
	snapshot["endpoints"] = map[string]string{"portald": ui.cfg.Portald, "clientmgr": ui.cfg.Clientmgr, "layer3d": ui.cfg.Layer3d}
	ui.mu.Lock()
	ui.snapshot = snapshot
	ui.mu.Unlock()
	ui.refreshTray(snapshot)
	return snapshot
}

func (ui *dashboardUI) getSnapshot() map[string]any {
	ui.mu.RLock()
	defer ui.mu.RUnlock()
	if ui.snapshot == nil {
		return nil
	}
	out := make(map[string]any, len(ui.snapshot))
	for key, value := range ui.snapshot {
		out[key] = value
	}
	return out
}

func (ui *dashboardUI) requestJSON(method, base, apiPath string, body any) requestResult {
	target, err := url.Parse(strings.TrimRight(base, "/") + apiPath)
	if err != nil {
		return requestResult{Error: "URL 无效: " + err.Error()}
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return requestResult{Error: "请求体序列化失败: " + err.Error()}
		}
		payload = bytes.NewReader(encoded)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(ui.cfg.Timeout)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target.String(), payload)
	if err != nil {
		return requestResult{Error: err.Error()}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ui.httpClient.Do(req)
	if err != nil {
		return requestResult{Error: err.Error()}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return requestResult{Status: resp.StatusCode, Error: err.Error()}
	}
	var decoded any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &decoded); err != nil {
			return requestResult{Status: resp.StatusCode, Error: "解析失败: " + err.Error()}
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return requestResult{Status: resp.StatusCode, Data: decoded, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	return requestResult{OK: true, Status: resp.StatusCode, Data: decoded}
}

func (ui *dashboardUI) apiCall(method, apiPath string, body any) requestResult {
	if !strings.HasPrefix(apiPath, "/") || strings.Contains(apiPath, "..") {
		return requestResult{Error: "非法 API 路径"}
	}
	if method == "" {
		method = http.MethodGet
	}
	return ui.requestJSON(strings.ToUpper(method), ui.cfg.Portald, apiPath, body)
}

func (ui *dashboardUI) retryLayer(gameID string) map[string]any {
	body := map[string]string{}
	if gameID != "" {
		body["game_id"] = gameID
	}
	result := ui.requestJSON(http.MethodPost, ui.cfg.Layer3d, "/api/retry", body)
	if !result.OK {
		return map[string]any{"ok": false, "retried": 0, "error": result.Error}
	}
	data, _ := result.Data.(map[string]any)
	retried, _ := data["retried"].(float64)
	return map[string]any{"ok": true, "retried": int(retried), "error": ""}
}

func (ui *dashboardUI) openPath(target string) map[string]any {
	snapshot := ui.getSnapshot()
	layer, _ := snapshot["layer"].(map[string]any)
	progress, _ := layer["progress"].([]any)
	allowed := false
	for _, entry := range progress {
		item, _ := entry.(map[string]any)
		if item["install_dir"] == target {
			allowed = true
			break
		}
	}
	if !allowed || target == "" {
		return map[string]any{"ok": false, "error": "路径不在白名单内"}
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("explorer.exe", "/select,"+target)
	case "darwin":
		command = exec.Command("open", "-R", target)
	default:
		command = exec.Command("xdg-open", filepath.Dir(target))
	}
	if err := command.Start(); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true}
}

func openExternal(rawURL string) map[string]any {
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

func (ui *dashboardUI) windowAction(action string) map[string]any {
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
	case "fullscreen":
		ui.window.Fullscreen()
	case "restore":
		ui.window.UnFullscreen()
		if ui.window.IsMaximised() {
			ui.window.UnMaximise()
		}
	case "close":
		ui.window.Hide()
	case "state":
		return map[string]any{"ok": true, "maximized": ui.window.IsMaximised()}
	default:
		return map[string]any{"ok": false, "error": "未知窗口操作: " + action}
	}
	return map[string]any{"ok": true}
}

func (ui *dashboardUI) translations() map[string]any {
	executable, _ := os.Executable()
	path := filepath.Join(filepath.Dir(executable), "..", "..", "docs", "translations.json")
	data, err := os.ReadFile(path)
	if err == nil {
		var translated map[string]any
		if json.Unmarshal(data, &translated) == nil {
			return translated
		}
	}
	return builtInTranslations
}

var builtInTranslations = map[string]any{
	"idc":                           map[string]string{"zh": "数据中心", "en": "IDC"},
	"disklessd":                     map[string]string{"zh": "无盘服务", "en": "Diskless Service"},
	"c-guardian": map[string]string{"zh": "顾客机守护", "en": "Guardian Service"},
	"portal-ui":                       map[string]string{"zh": "门户中心", "en": "Portal Center"},
	"clientmgrd":                    map[string]string{"zh": "客户机管理", "en": "Client Manager"},
	"layer3d":                       map[string]string{"zh": "游戏更新服务", "en": "Game Update Service"},
	"c-patcher":  map[string]string{"zh": "补丁服务", "en": "Patch Service"},
	"cashierd":                      map[string]string{"zh": "收银台服务端", "en": "Cashier Server"},
	"c-ui":       map[string]string{"zh": "顾客客户端", "en": "Client UI"},
	"cashier":              map[string]string{"zh": "收银台", "en": "Cashier Terminal"},
	"clients":                       map[string]string{"zh": "客户机", "en": "Clients"},
}

func (ui *dashboardUI) createTray(icon []byte) {
	menu := ui.app.NewMenu()
	menu.Add("显示 / 隐藏看板").OnClick(func(*application.Context) {
		if ui.window.IsVisible() {
			ui.window.Hide()
		} else {
			ui.window.Show().Focus()
		}
	})
	ui.statusItems = []*application.MenuItem{
		menu.Add("数据源：等待状态"),
		menu.Add("连接：--"),
		menu.Add("客户机：--"),
		menu.Add("游戏分发：--"),
	}
	for _, item := range ui.statusItems {
		item.SetEnabled(false)
	}
	menu.AddSeparator()
	menu.Add("立即刷新").OnClick(func(*application.Context) { ui.refresh() })
	menu.Add("退出").OnClick(func(*application.Context) {
		ui.mu.Lock()
		ui.quitting = true
		ui.mu.Unlock()
		ui.app.Quit()
	})
	ui.trayMenu = menu
	ui.tray = ui.app.SystemTray.New()
	ui.tray.SetIcon(icon)
	ui.tray.SetTooltip("三叶芽 服务端看板")
	ui.tray.SetMenu(menu)
	ui.tray.OnClick(func() {})
	ui.tray.OnDoubleClick(func() {
		if ui.window.IsVisible() {
			ui.window.Hide()
		} else {
			ui.window.Show().Focus()
		}
	})
	ui.tray.OnRightClick(ui.tray.ShowMenu)
}

func (ui *dashboardUI) refreshTray(snapshot map[string]any) {
	conns, _ := snapshot["conns"].(map[string]any)
	summary, _ := conns["summary"].(map[string]any)
	endpoints, _ := conns["endpoints"].([]any)
	machines, _ := snapshot["machines"].([]any)
	layer, _ := snapshot["layer"].(map[string]any)
	progress, _ := layer["progress"].([]any)
	online, done, failed, down := 0, 0, 0, 0
	for _, machine := range machines {
		item, _ := machine.(map[string]any)
		if item["status"] == "online" {
			online++
		}
	}
	for _, entry := range progress {
		item, _ := entry.(map[string]any)
		switch item["status"] {
		case "done":
			done++
		case "failed":
			failed++
		}
	}
	for _, entry := range endpoints {
		item, _ := entry.(map[string]any)
		if status, ok := item["status"].(string); ok && status != "up" {
			down++
		}
	}
	errorsPresent := snapshot["conns_err"] != "" || snapshot["overview_err"] != "" || snapshot["machines_err"] != "" || snapshot["layer_err"] != ""
	source := "数据源：正常"
	if errorsPresent {
		source = "数据源：异常"
	}
	ui.statusItems[0].SetLabel(source)
	ui.statusItems[1].SetLabel(fmt.Sprintf("连接：%v / %d，端点异常 %d", summary["online"], len(endpoints), down))
	ui.statusItems[2].SetLabel(fmt.Sprintf("客户机：%d / %d 在线", online, len(machines)))
	ui.statusItems[3].SetLabel(fmt.Sprintf("游戏分发：%d 完成，%d 失败", done, failed))
	ui.trayMenu.Update()
	ui.tray.SetTooltip(source + " | 客户机在线 " + strconv.Itoa(online) + " | 分发失败 " + strconv.Itoa(failed))
}

func (ui *dashboardUI) captureToFile(kind string) map[string]any {
	filename, filter := "portal-topology.png", "PNG 图片"
	if kind == "gif" {
		filename, filter = "portal-topology.gif", "GIF 动画"
	}
	path, err := ui.app.Dialog.SaveFile().
		SetFilename(filename).
		SetMessage("保存连接拓扑").
		AddFilter(filter, "*."+kind).
		AttachToWindow(ui.window).
		PromptForSingleSelection()
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	if path == "" {
		return map[string]any{"ok": true, "canceled": true}
	}
	data, err := ui.capture(kind)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	if err := writeCapture(path, data); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "path": path}
}

func (ui *dashboardUI) capture(kind string) ([]byte, error) {
	id := strconv.FormatUint(ui.nextCapture.Add(1), 10)
	result := make(chan captureResult, 1)
	ui.capturesMu.Lock()
	ui.captures[id] = result
	ui.capturesMu.Unlock()
	defer func() {
		ui.capturesMu.Lock()
		delete(ui.captures, id)
		ui.capturesMu.Unlock()
	}()
	options, _ := json.Marshal(map[string]any{
		"frames":   max(ui.cfg.GifFrames, 8),
		"interval": max(ui.cfg.GifEvery, 40),
		"width":    ui.cfg.GifWidth,
		"colors":   ui.cfg.GifColors,
	})
	js := fmt.Sprintf("window.__captureTopology(%q,%q,%s)", kind, id, options)
	ui.window.ExecJS(js)
	select {
	case captured := <-result:
		return captured.data, captured.err
	case <-time.After(3 * time.Minute):
		return nil, errors.New("拓扑截图等待超时")
	}
}

func (ui *dashboardUI) handleCaptureResult(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	ui.capturesMu.Lock()
	result := ui.captures[id]
	ui.capturesMu.Unlock()
	if result == nil {
		http.Error(w, "unknown capture request", http.StatusNotFound)
		return
	}
	if message := r.URL.Query().Get("error"); message != "" {
		result <- captureResult{err: errors.New(message)}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	if err != nil {
		result <- captureResult{err: err}
		http.Error(w, "read capture: "+err.Error(), http.StatusBadRequest)
		return
	}
	result <- captureResult{data: data}
	w.WriteHeader(http.StatusNoContent)
}

func (ui *dashboardUI) exportGIFOnStartup() {
	select {
	case <-ui.ready:
	case <-time.After(60 * time.Second):
		log.Print("拓扑 GIF 导出失败: 等待界面初始化超时")
		ui.app.Quit()
		return
	}
	data, err := ui.capture("gif")
	if err == nil {
		err = writeCapture(ui.cfg.ExportGIF, data)
	}
	if err != nil {
		log.Printf("拓扑 GIF 导出失败: %v", err)
	} else {
		log.Printf("拓扑 GIF 已导出: %s（%d B）", ui.cfg.ExportGIF, len(data))
	}
	time.AfterFunc(150*time.Millisecond, ui.app.Quit)
}

func writeCapture(path string, data []byte) error {
	if path == "" {
		return errors.New("输出路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create capture directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write capture: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode bridge response: %v", err)
	}
}
