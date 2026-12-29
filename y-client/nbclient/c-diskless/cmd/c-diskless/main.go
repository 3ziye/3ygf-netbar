// c-diskless is the client-machine diskless boot agent: it mounts a session on
// disklessd, exposes a local HTTP block protocol plus a local iSCSI target
// (for native OS iSCSI initiators / virtual disk) backed by the proxy, caches
// read blocks, coalesces diff writes and flushes them back, and automatically
// remounts when the session disappears.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	diskV "c-diskless"
	"c-diskless/internal/agent"
	"netbar-common/config"
	"netbar-common/iscsi"
)

type disklessAgentConfig struct {
	Addr           string          `json:"addr"`
	Diskless       string          `json:"diskless"`
	MachineID      string          `json:"machine-id"`
	Image          string          `json:"image"`
	CacheMB        int             `json:"cache-mb"`
	FlushInterval  config.Duration `json:"flush-interval"`
	RetryCount     int             `json:"retry-count"`
	RetryInterval  config.Duration `json:"retry-interval"`
	RequestTimeout config.Duration `json:"request-timeout"`
	AutoMount      bool            `json:"auto-mount"`
	UnmountOnExit  bool            `json:"unmount-on-exit"`

	IscsiAddr       string `json:"iscsi-addr"`
	IscsiIQN        string `json:"iscsi-iqn"`
	IscsiCHAPUser   string `json:"iscsi-chap-user"`
	IscsiCHAPSecret string `json:"iscsi-chap-secret"`
}

func main() {
	cfg := disklessAgentConfig{
		Addr: "127.0.0.1:23002", Diskless: "http://127.0.0.1:22005",
		CacheMB: 64, FlushInterval: config.Duration(time.Second),
		RetryCount: 3, RetryInterval: config.Duration(time.Second),
		RequestTimeout: config.Duration(15 * time.Second),
		AutoMount:      true, UnmountOnExit: true,
		IscsiAddr: "127.0.0.1:3260", IscsiIQN: "iqn.2024-01.netbar:c-diskless",
	}
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 c-diskless.json）")
	flag.Parse()
	if err := config.Load(*configPath, "c-diskless.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 支持与门户中心一致的环境变量覆盖（多机部署时指向独立无盘服务器）。
	if v := strings.TrimSpace(os.Getenv("NETBAR_DISKLESSD_URL")); v != "" {
		cfg.Diskless = v
	}
	machineID := strings.TrimSpace(cfg.MachineID)
	if machineID == "" {
		if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
			machineID = strings.TrimSpace(h)
		} else {
			machineID = "A01"
		}
	}
	iscsiAddr := strings.TrimSpace(cfg.IscsiAddr)
	iscsiIQN := strings.TrimSpace(cfg.IscsiIQN)
	if iscsiIQN == "" {
		iscsiIQN = "iqn.2024-01.netbar:c-diskless"
	}
	reportedIQN := ""
	if iscsiAddr != "" {
		reportedIQN = iscsiIQN
	}

	ag := agent.New(agent.Config{
		Diskless:       cfg.Diskless,
		MachineID:      machineID,
		Image:          strings.TrimSpace(cfg.Image),
		CacheMB:        cfg.CacheMB,
		FlushInterval:  time.Duration(cfg.FlushInterval),
		RetryCount:     cfg.RetryCount,
		RetryInterval:  time.Duration(cfg.RetryInterval),
		RequestTimeout: time.Duration(cfg.RequestTimeout),
		AutoMount:      cfg.AutoMount,
		UnmountOnExit:  cfg.UnmountOnExit,
		Version:        diskV.Version,
		ISCSIAddr:      iscsiAddr,
		ISCSIIQN:       reportedIQN,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go ag.Run(ctx)

	// 本机 iSCSI 虚拟盘：把 OS 原生 iSCSI 发起端（Windows iSCSI Initiator /
	// Linux open-iscsi 等）的块读写映射到无盘 HTTP 代理后端。
	if iscsiAddr != "" {
		target := iscsi.NewServer(iscsi.Config{
			IQN:        iscsiIQN,
			CHAPUser:   cfg.IscsiCHAPUser,
			CHAPSecret: cfg.IscsiCHAPSecret,
			Logf:       log.Printf,
			Open: func(initiator string) (iscsi.Backend, error) {
				mountCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if _, err := ag.EnsureMounted(mountCtx); err != nil {
					return nil, err
				}
				log.Printf("[c-diskless] 本机 iSCSI 虚拟盘已连接 initiator=%s target=%s", initiator, iscsiIQN)
				return ag.BlockBackend(), nil
			},
		})
		go func() {
			if err := target.ListenAndServe(ctx, iscsiAddr); err != nil && ctx.Err() == nil {
				log.Printf("[c-diskless] 本机 iSCSI 监听 %s 失败（HTTP 代理仍可用）: %v", iscsiAddr, err)
			}
		}()
	}

	srv := &http.Server{Addr: cfg.Addr, Handler: ag.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[c-diskless] 监听 %s 失败: %v", cfg.Addr, err)
		}
	}()
	log.Printf("[c-diskless] %s 启动 监听=%s 无盘=%s 机位=%s 镜像=%s 缓存=%dMB 回写间隔=%s 自动挂载=%v 本机iSCSI=%s(%s)",
		diskV.Version, cfg.Addr, cfg.Diskless, machineID, cfg.Image, cfg.CacheMB,
		time.Duration(cfg.FlushInterval), cfg.AutoMount, iscsiAddr, reportedIQN)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[c-diskless] HTTP 服务关闭异常: %v", err)
	}
	ag.Shutdown(shutdownCtx)
	log.Printf("[c-diskless] 已退出")
}
