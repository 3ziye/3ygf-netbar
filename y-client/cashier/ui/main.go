//go:build wails

package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon.png
var appIcon []byte

const cashierAppURL = "http://wails.localhost/"

// nativeThemePath 供收银台页面把当前皮肤同步给原生窗口（标题栏配色）。
const nativeThemePath = "/__cashier-ui/theme"

func normalizeCashierTheme(theme string) string {
	switch theme {
	case "eye", "dark":
		return theme
	default:
		return "light"
	}
}

const serviceWaitPage = `<!doctype html>
<html lang="zh-CN">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>三叶芽 · 收银台</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f7fb;color:#0f172a;font:16px "Segoe UI",sans-serif}
main{text-align:center}p{color:#5b6b82} .spinner{width:28px;height:28px;margin:auto;border:3px solid #d8e1ec;border-top-color:#0284c7;border-radius:50%;animation:spin .8s linear infinite}
@keyframes spin{to{transform:rotate(360deg)}}
</style>
<main><div class="spinner"></div><h2>正在连接收银服务</h2><p>服务启动后会自动打开收银台…</p></main>
<script>
try{var t=localStorage.getItem('netbar.cashier.theme');if(t==='light'||t==='eye'||t==='dark')fetch('/__cashier-ui/theme?theme='+t,{cache:'no-store'}).catch(function(){})}catch(_){}
async function check(){try{const response=await fetch("/health",{cache:"no-store"});if(response.ok)location.replace("/")}catch{}}
check();setInterval(check,2000)
</script>
</html>`

func main() {
	executable, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	workingDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("resolve working directory: %v", err)
	}
	base, err := resolveBase(os.Args[1:], os.Getenv, executable, workingDir)
	if err != nil {
		log.Fatal(err)
	}
	target, err := url.Parse(base)
	if err != nil {
		log.Fatalf("parse cashier URL: %v", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if r.URL.Path != "/health" {
			log.Printf("cashier request %s failed: %v", r.URL.Path, err)
		}
		http.Error(w, fmt.Sprintf("收银服务暂不可用：%v", err), http.StatusBadGateway)
	}

	var cashierWindow *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "cashier-ui",
		Description: "三叶芽 · 收银台",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == nativeThemePath {
					theme := normalizeCashierTheme(r.URL.Query().Get("theme"))
					application.InvokeAsync(func() { applyNativeWindowTheme(cashierWindow, theme) })
					w.WriteHeader(http.StatusNoContent)
					return
				}
				if r.URL.Path == "/" {
					ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
					defer cancel()
					req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
					if err != nil {
						http.Error(w, "收银服务地址无效", http.StatusBadGateway)
						return
					}
					resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
					if err != nil || resp.StatusCode != http.StatusOK {
						if resp != nil {
							_, _ = io.Copy(io.Discard, resp.Body)
							_ = resp.Body.Close()
						}
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						w.WriteHeader(http.StatusServiceUnavailable)
						_, _ = io.WriteString(w, serviceWaitPage)
						return
					}
					_ = resp.Body.Close()
				}
				proxy.ServeHTTP(w, r)
			}),
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "cashier",
		Title:                      "三叶芽 · 收银台",
		Width:                      1360,
		Height:                     900,
		MinWidth:                   1024,
		MinHeight:                  680,
		BackgroundColour:           application.NewRGB(244, 247, 251),
		URL:                        "/",
		DefaultContextMenuDisabled: true,
		Windows: application.WindowsWindow{
			Theme: application.Light,
		},
	})
	cashierWindow = window
	window.HideMenuBar()

	var quitting atomic.Bool
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !quitting.Load() {
			event.Cancel()
			window.Hide()
		}
	})

	showWindow := func() {
		window.Show().Focus()
	}

	trayMenu := app.NewMenu()
	trayMenu.Add("显示收银台").OnClick(func(*application.Context) {
		window.SetURL(cashierAppURL)
		showWindow()
	})
	trayMenu.Add("刷新页面").OnClick(func(*application.Context) {
		window.Reload()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("服务连接状态").OnClick(func(*application.Context) {
		window.SetURL(cashierAppURL + "health")
		showWindow()
	})

	autostartEnabled, err := app.Autostart.IsEnabled()
	if err != nil {
		log.Printf("read autostart state: %v", err)
	}
	autostartItem := trayMenu.AddCheckbox("开机自启", autostartEnabled)
	autostartItem.OnClick(func(*application.Context) {
		var err error
		if autostartItem.Checked() {
			err = app.Autostart.Enable()
		} else {
			err = app.Autostart.Disable()
		}
		if err != nil {
			log.Printf("update autostart setting: %v", err)
			autostartItem.SetChecked(!autostartItem.Checked())
			trayMenu.Update()
		}
	})
	trayMenu.AddSeparator()
	trayMenu.Add("退出").OnClick(func(*application.Context) {
		quitting.Store(true)
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(appIcon)
	tray.SetTooltip("三叶芽 · 收银台")
	tray.SetMenu(trayMenu)
	tray.OnClick(func() {})
	tray.OnDoubleClick(func() {
		showWindow()
	})
	tray.OnRightClick(tray.ShowMenu)

	if err := app.Run(); err != nil {
		log.Fatalf("run cashier UI: %v", err)
	}
}
