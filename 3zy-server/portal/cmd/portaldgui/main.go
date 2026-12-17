// portaldgui is the server dashboard: an Ebitengine UI showing connection status (IDC/diskless/client daemons/six business modules),
// the client list, layer3 P2P progress, and service status. Data comes from the HTTP APIs of portald / clientmgrd / layer3d.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"netbar-server/internal/dashboard"
	"netbar-server/internal/gui"
)

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 portaldgui.json；配置文件只对未在命令行显式给出的参数生效）")
	portald := flag.String("portald", "http://127.0.0.1:19001", "portald 地址（连接拓扑与服务状态数据源）")
	clientmgr := flag.String("clientmgr", "http://127.0.0.1:9103", "clientmgr服务地址（客户机列表数据源）")
	layer3 := flag.String("layer3d", "http://127.0.0.1:19220", "layer3服务地址（P2P 进度数据源）")
	interval := flag.Duration("interval", 2*time.Second, "数据刷新间隔")
	timeout := flag.Duration("timeout", 2*time.Second, "单次拉取超时")
	width := flag.Int("width", 1200, "窗口宽度")
	height := flag.Int("height", 720, "窗口高度")
	view := flag.Int("view", 0, "初始视图：0 连接拓扑 1 客户机列表 2 layer3 P2P 3 服务状态")
	snapshot := flag.String("snapshot", "", "截图输出路径（PNG）；指定后渲染指定帧即截图退出，用于验证渲染")
	snapshotFrame := flag.Int("snapshot-frame", 90, "截图在第几帧执行")
	flag.Parse()
	loadConfig(*configPath, "portaldgui.json")

	poller := dashboard.New(*portald, *clientmgr, *layer3, *interval, *timeout)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go poller.Run(ctx)

	g, err := gui.New(poller, loadFontData(), *width, *height)
	if err != nil {
		log.Fatalf("初始化看板失败: %v", err)
	}
	g.SetView(*view)
	if *snapshot != "" {
		g.SetSnapshot(*snapshot, *snapshotFrame)
		ebiten.SetWindowResizingMode(ebiten.WindowResizingModeDisabled)
	}

	ebiten.SetWindowTitle("3zy-server看板")
	ebiten.SetWindowSize(*width, *height)
	if err := ebiten.RunGame(g); err != nil {
		if err == gui.ErrSnapshotDone {
			return
		}
		log.Fatal(err)
	}
}

// loadFontData reads a Chinese font from Windows system fonts (same candidate list as the client UI).
// TODO: embed an open-source Chinese font (Source Han Sans) via go:embed to avoid tofu boxes on machines without fonts.
func loadFontData() []byte {
	for _, p := range []string{
		`C:\Windows\Fonts\simhei.ttf`, // SimHei
		`C:\Windows\Fonts\Deng.ttf`,   // DengXian
		`C:\Windows\Fonts\msyh.ttf`,
		`C:\Windows\Fonts\simfang.ttf`,
	} {
		if data, err := os.ReadFile(p); err == nil {
			log.Printf("使用字体: %s", p)
			return data
		}
	}
	log.Printf("未找到系统中文字体，界面文字可能无法显示")
	return nil
}

// loadConfig reads a JSON config file and applies entries to the corresponding command-line flags.
// Precedence: explicit command-line flags > config file > flag defaults.
// If path is empty, defaultName next to the executable is used; a missing file is silently skipped (out-of-the-box).
// Relative paths in the config file are resolved against the working directory at startup.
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
			continue // explicitly set on the command line; do not override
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
