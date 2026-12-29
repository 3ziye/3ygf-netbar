// layer3d is the server-side layer3 program:
// it downloads game resource packages from IDC (full zip + launch config) via HTTP Range chunked downloads with resume,
// transfers chunks between servers over P2P, and periodically reports update status to IDC.
// Configuration comes from resource-layer3d.json next to the exe or in the working directory (-config overrides the path).
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"netbar-common/config"
	"netbar-common/httpx"
	layer3ver "resource-layer3d"
	"resource-layer3d/internal/layer"
)

type layer3Config struct {
	Addr     string `json:"addr"`
	IDC      string `json:"idc"`
	ServerID string `json:"server-id"`
	Secret   string `json:"secret"`
	Name     string `json:"name"`
	Peers    string `json:"peers"`
	PeerURL  string `json:"peer-url"`
	Data     string `json:"data"`
	DB       string `json:"db"`
	DSN      string `json:"dsn"`
	Chunk    int64  `json:"chunk"`
	Poll     int    `json:"poll"`
	Report   int    `json:"report"`
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 resource-layer3d.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg layer3Config
	if err := config.Defaults("resource-layer3d", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("resource-layer3d", *configPath, "resource-layer3d.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "resource-layer3d.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	store, err := layer.OpenStore(cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开状态库失败: %v", err)
	}
	defer store.Close()

	peerList := []string{}
	for _, p := range strings.Split(cfg.Peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			peerList = append(peerList, p)
		}
	}

	svc, err := layer.New(layer.Config{
		ServerID: cfg.ServerID, Secret: cfg.Secret, Name: cfg.Name, Version: layer3ver.Version,
		IDCURL: cfg.IDC, PeerAddr: cfg.Addr, PeerURL: cfg.PeerURL, Peers: peerList, DataDir: cfg.Data,
		ChunkSize: cfg.Chunk << 20, Poll: time.Duration(cfg.Poll) * time.Second,
		ReportInterval: time.Duration(cfg.Report) * time.Second, Store: store,
	})
	if err != nil {
		log.Fatalf("初始化layer3失败: %v", err)
	}

	root := http.NewServeMux()
	httpx.RegisterMetrics(root, "resource-layer3d", layer3ver.Version)
	root.Handle("/", svc.Handler())
	go func() {
		log.Printf("[layer3d] P2P/状态服务监听 %s", cfg.Addr)
		if err := http.ListenAndServe(cfg.Addr, httpx.Wrap("resource-layer3d", root)); err != nil {
			log.Printf("[layer3d] HTTP 服务退出: %v", err)
		}
	}()

	if err := svc.Run(); err != nil {
		log.Fatalf("[layer3d] 运行失败: %v", err)
	}
}
