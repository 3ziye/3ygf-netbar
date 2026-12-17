package main

// 3zy-client UI (Ebitengine): connects only to the local Go daemon (guardiand :19100).
// Flags:
//   -base        daemon address (default http://127.0.0.1:19100)
//   -token-file  daemon token file path (default %APPDATA%/netbar/guardian.token)
//   -log-file    UI log file path (default %APPDATA%/netbar/ui.log)
//
// Design constraint: guardiand may not be running yet, so the UI must not exit;
// it opens normally, reports "daemon not ready", and connects automatically once the daemon starts.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
	"netbar-common/config"
	"netbar-ui/internal/client"
	"netbar-ui/internal/ui"
)

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 NetBarUI.json；配置文件只对未在命令行显式给出的参数生效）")
	base := flag.String("base", client.DefaultBaseURL, "本机守护服务地址")
	tokenFile := flag.String("token-file", "", "守护服务 token 文件路径")
	logFile := flag.String("log-file", "", "界面日志文件路径")
	snapshot := flag.String("snapshot", "", "截图输出路径（PNG）；指定后界面渲染一帧即截图退出，用于验证渲染")
	snapshotFrame := flag.Int("snapshot-frame", 60, "截图在第几帧执行")
	detail := flag.String("detail", "", "启动时直接打开指定菜单条目的详情页（配合 -snapshot 验证详情页渲染）")
	sidebar := flag.String("sidebar", "", "启动时直接选中指定左侧菜单 ID（配合 -snapshot 验证菜单选中与过滤）")
	flag.Parse()
	config.Load(*configPath, "NetBarUI.json")

	setupLog(*logFile)

	// A missing token isn't fatal: the UI must connect on its own if the daemon starts late.
	cli := client.New(*base, *tokenFile)
	if err := cli.TokenError(); err != nil {
		log.Printf("守护服务 token 暂不可用（%s）：界面继续启动并自动重试", err)
	}

	events := make(chan client.Event, 32)
	go cli.Run(events)

	g := ui.NewGame(cli, events)

	// Snapshot mode: render the given number of frames, save a PNG, and exit — used to verify rendering.
	if *snapshot != "" {
		g.SetSnapshot(*snapshot, *snapshotFrame)
	}
	if *detail != "" {
		g.OpenDetail(*detail)
	}
	if *sidebar != "" {
		g.SelectSidebar(*sidebar)
	}

	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle(g.AppTitle())
	// Custom game-style window header: remove the system title bar; internal/ui draws drag/minimize/close.
	ebiten.SetWindowDecorated(false)
	// Ebitengine disables user resizing by default, and MaximizeWindow() is then a no-op.
	// The custom maximize button needs native maximization, so enable resizing mode.
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowSizeLimits(960, 540, -1, -1)
	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ui.ErrSnapshotDone) && !errors.Is(err, ui.ErrWindowClosed) {
		log.Printf("界面运行结束: %v", err)
	}
}

// setupLog writes logs to both console and file. When the UI is packaged as a GUI-subsystem app
// there is no console window, so failing to write stderr is normal and must not lose the file log;
// hence tolerantWriter: one failing destination doesn't affect the others.
func setupLog(path string) {
	if path == "" {
		path = defaultLogFile()
	}
	log.SetFlags(log.Ldate | log.Ltime)
	writers := []io.Writer{}
	if os.Stderr != nil {
		writers = append(writers, os.Stderr)
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err == nil {
				writers = append(writers, f)
			}
		}
	}
	if len(writers) == 0 {
		return
	}
	log.SetOutput(&tolerantWriter{writers: writers})
}

// tolerantWriter writes to several destinations in turn, ignoring errors from any single one.
type tolerantWriter struct {
	writers []io.Writer
}

func (t *tolerantWriter) Write(p []byte) (int, error) {
	for _, w := range t.writers {
		_, _ = w.Write(p)
	}
	return len(p), nil
}

func defaultLogFile() string {
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "netbar", "ui.log")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "netbar", "ui.log")
}

// Tags logs with a version so build batches can be identified during troubleshooting.
func init() {
	log.SetPrefix(fmt.Sprintf("[NetBarUI] "))
}
