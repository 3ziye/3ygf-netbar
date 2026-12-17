// layer3d is the server-side layer3 program:
// it downloads game resource packages from IDC (full zip + launch config) via HTTP Range chunked downloads with resume,
// transfers chunks between servers over P2P, and periodically reports update status to IDC.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"netbar-layer3d/internal/layer"
)

func main() {
	addr := flag.String("addr", ":19220", "P2P/状态服务监听地址")
	idc := flag.String("idc", "http://127.0.0.1:19000", "IDC 地址")
	serverID := flag.String("server-id", "server-01", "服务端编号（与 portald 一致）")
	secret := flag.String("secret", "netbar-secret", "服务端登录 IDC 的预共享密钥")
	name := flag.String("name", "", "门店名称")
	version := flag.String("version", "1.0", "服务端版本")
	peers := flag.String("peers", "", "其它layer3节点地址，逗号分隔，如 http://10.0.0.2:19220")
	dataDir := flag.String("data", "data", "缓存/安装目录")
	dbPath := flag.String("db", "data/layer3d.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", os.Getenv("NETBAR_MYSQL_DSN"), "MySQL DSN，非空时优先")
	chunkMB := flag.Int64("chunk", 4, "分块大小（MB）")
	pollMin := flag.Int("poll", 10, "拉取游戏清单间隔（分钟）")
	reportSec := flag.Int("report", 30, "上报更新进度间隔（秒）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 layer3d.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "layer3d.json")

	store, err := layer.OpenStore(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开状态库失败: %v", err)
	}
	defer store.Close()

	peerList := []string{}
	for _, p := range strings.Split(*peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			peerList = append(peerList, p)
		}
	}

	svc, err := layer.New(layer.Config{
		ServerID: *serverID, Secret: *secret, Name: *name, Version: *version,
		IDCURL: *idc, PeerAddr: *addr, Peers: peerList, DataDir: *dataDir,
		ChunkSize: *chunkMB << 20, Poll: time.Duration(*pollMin) * time.Minute,
		ReportInterval: time.Duration(*reportSec) * time.Second, Store: store,
	})
	if err != nil {
		log.Fatalf("初始化layer3失败: %v", err)
	}

	go func() {
		log.Printf("[layer3d] P2P/状态服务监听 %s", *addr)
		if err := http.ListenAndServe(*addr, svc.Handler()); err != nil {
			log.Printf("[layer3d] HTTP 服务退出: %v", err)
		}
	}()

	if err := svc.Run(); err != nil {
		log.Fatalf("[layer3d] 运行失败: %v", err)
	}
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
