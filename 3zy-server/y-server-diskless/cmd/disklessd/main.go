// disklessd 无盘服务（Go 实现版，替代原 C++ 骨架）。
//
// 职责：母盘只读共享 + 每顾客机独立差分回写 + 秒级还原 + 机位授权。
// 挂载会话前反向调用 portald /api/diskless/auth?machine_id= 校验授权；
// 顾客机侧驱动与守护程序由 3zy-client 提供，本机只承担服务端部分。
// 配置来自同目录或当前目录的 y-server-diskless.json（-config 可指定其他路径）。
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"netbar-common/config"
	disklessver "netbar-disklessd"
	"netbar-disklessd/internal/server"
)

type disklessConfig struct {
	Addr       string `json:"addr"`
	Portal     string `json:"portal"`
	Data       string `json:"data"`
	Chunk      int64  `json:"chunk"`
	StrictAuth bool   `json:"strict-auth"`
}

func main() {
	cfg := disklessConfig{Addr: ":9105", Portal: "http://127.0.0.1:19001", Data: "data", Chunk: 4, StrictAuth: true}
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 y-server-diskless.json）")
	flag.Parse()
	if err := config.Load(*configPath, "y-server-diskless.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	srv, err := server.New(cfg.Data, cfg.Portal, cfg.StrictAuth, cfg.Chunk)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	srv.SetVersion(disklessver.Version)
	mux := http.NewServeMux()
	srv.Register(mux)

	log.Printf("disklessd %s 监听 %s（portal=%s data=%s chunk=%dMB strict-auth=%v）",
		disklessver.Version, cfg.Addr, cfg.Portal, cfg.Data, cfg.Chunk, cfg.StrictAuth)
	httpSrv := &http.Server{Addr: cfg.Addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(httpSrv.ListenAndServe())
}
