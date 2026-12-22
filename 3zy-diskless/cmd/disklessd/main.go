// disklessd 无盘服务（Go 实现版，替代原 C++ 骨架）。
//
// 职责：母盘只读共享 + 每顾客机独立差分回写 + 秒级还原 + 机位授权。
// 挂载会话前反向调用 portald /api/diskless/auth?machine_id= 校验授权；
// 顾客机侧驱动与守护程序由 3zy-client 提供，本机只承担服务端部分。
// 后续将独立部署到无盘服务器（与门店服务器分离），通过 -portal 指向门户中心。
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"netbar-disklessd/internal/server"
)

func main() {
	var (
		addr       = flag.String("addr", ":9105", "监听地址")
		portal     = flag.String("portal", "http://127.0.0.1:19001", "portald 地址（机位授权）")
		data       = flag.String("data", "data", "数据目录（母盘与差分盘）")
		chunkMB    = flag.Int64("chunk", 4, "分块大小 MB")
		strictAuth = flag.Bool("strict-auth", true, "portal 不可达时是否拒绝挂载")
	)
	flag.Parse()

	srv, err := server.New(*data, *portal, *strictAuth, *chunkMB)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	mux := http.NewServeMux()
	srv.Register(mux)

	log.Printf("disklessd 监听 %s（portal=%s data=%s chunk=%dMB strict-auth=%v）",
		*addr, *portal, *data, *chunkMB, *strictAuth)
	httpSrv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(httpSrv.ListenAndServe())
}
