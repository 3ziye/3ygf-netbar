// patchd is the client-machine patcher:
//   - on startup it periodically (default hourly) fetches IDC patch config via the store server;
//   - downloads zip patches on demand, verifies SHA-256, and extracts/applies them;
//   - shares patches P2P with peers on the same subnet to reduce IDC requests.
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

	"netbar-patchd/internal/downloader"
)

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 patchd.json；配置文件只对未在命令行显式给出的参数生效）")
	peerAddr := flag.String("peer-addr", ":19210", "P2P 节点监听地址（同时提供 /health、/api/ping、/api/patch/{id}）")
	portal := flag.String("portal", "http://127.0.0.1:19001", "门店服务端地址（补丁配置与文件经它代理）")
	peers := flag.String("peers", "", "同网段 peer 地址列表，逗号分隔，如 http://10.0.0.12:19210,http://10.0.0.13:19210")
	poll := flag.Duration("poll", time.Hour, "拉取补丁配置间隔（默认 1 小时，测试可调短）")
	data := flag.String("data", "data", "补丁缓存与状态目录")
	dbPath := flag.String("db", "data/patchd.db", "SQLite 状态库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	nodeID := flag.String("node-id", "", "本节点编号（默认自动生成）")
	flag.Parse()
	loadConfig(*configPath, "patchd.json")

	store, err := downloader.OpenStore(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开补丁状态库失败: %v", err)
	}
	defer store.Close()

	peerList := []string{}
	for _, p := range strings.Split(*peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			peerList = append(peerList, p)
		}
	}
	if *nodeID == "" {
		*nodeID = fmt.Sprintf("node-%d", os.Getpid())
	}

	d, err := downloader.New(downloader.Config{
		NodeID: *nodeID, PeerAddr: *peerAddr, PortalURL: *portal,
		Peers: peerList, Poll: *poll, DataDir: *data, Store: store,
	})
	if err != nil {
		log.Fatalf("初始化patcher失败: %v", err)
	}

	// P2P node service: other client machines can pull cached patches from this node.
	go func() {
		log.Printf("[patchd] P2P 节点监听 %s", *peerAddr)
		if err := http.ListenAndServe(*peerAddr, d.Handler()); err != nil {
			log.Printf("[patchd] P2P 节点服务退出: %v", err)
		}
	}()

	d.Run()
}

// loadConfig reads a JSON config file and applies entries to the matching CLI flags.
// Priority: explicit CLI args > config file > flag defaults.
// An empty path uses defaultName next to the exe; a missing file is silently skipped (works out of the box).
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
			log.Printf("[patchd] 读取配置文件 %s 失败: %v", path, err)
		}
		return
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		log.Printf("[patchd] 配置文件 %s 格式错误（应为 JSON 对象）: %v", path, err)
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
			log.Printf("[patchd] 配置文件包含未知配置项 %q，已忽略", k)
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
			log.Printf("[patchd] 配置项 %s 设置失败: %v", k, err)
			continue
		}
		applied++
	}
	log.Printf("[patchd] 已加载配置文件 %s（生效 %d 项）", path, applied)
}
