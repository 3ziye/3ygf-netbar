// c-patcher is the client-machine c-patcher:
//   - on startup it periodically (default hourly) fetches IDC patch config via the store server;
//   - downloads zip patches on demand, verifies SHA-256, and extracts/applies them;
//   - shares patches P2P with peers on the same subnet to reduce IDC requests.
//
// Configuration comes from c-patcher.json next to the exe or in the working directory (-config overrides the path).
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"netbar-common/config"
	patcherver "c-patcher"
	"c-patcher/internal/downloader"
)

type patchConfig struct {
	PeerAddr string          `json:"peer-addr"`
	Portal   string          `json:"portal"`
	Peers    string          `json:"peers"`
	Poll     config.Duration `json:"poll"`
	Data     string          `json:"data"`
	DB       string          `json:"db"`
	DSN      string          `json:"dsn"`
	NodeID   string          `json:"node-id"`
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 c-patcher.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg patchConfig
	if err := config.Defaults("c-patcher", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("c-patcher", *configPath, "c-patcher.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "c-patcher.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	store, err := downloader.OpenStore(cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开补丁状态库失败: %v", err)
	}
	defer store.Close()

	peerList := []string{}
	for _, p := range strings.Split(cfg.Peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			peerList = append(peerList, p)
		}
	}
	nodeID := cfg.NodeID
	if nodeID == "" {
		nodeID = fmt.Sprintf("node-%d", os.Getpid())
	}

	d, err := downloader.New(downloader.Config{
		NodeID: nodeID, PeerAddr: cfg.PeerAddr, PortalURL: cfg.Portal,
		Peers: peerList, Poll: time.Duration(cfg.Poll), DataDir: cfg.Data, Store: store, Version: patcherver.Version,
	})
	if err != nil {
		log.Fatalf("初始化c-patcher失败: %v", err)
	}

	// P2P node service: other client machines can pull cached patches from this node.
	go func() {
		log.Printf("[c-patcher] %s P2P 节点监听 %s", patcherver.Version, cfg.PeerAddr)
		if err := http.ListenAndServe(cfg.PeerAddr, d.Handler()); err != nil {
			log.Printf("[c-patcher] P2P 节点服务退出: %v", err)
		}
	}()

	d.Run()
}
