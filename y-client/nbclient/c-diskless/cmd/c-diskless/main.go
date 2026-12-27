// c-diskless is the client-machine diskless boot agent: it mounts a session on
// disklessd, exposes a local HTTP block protocol for the block driver/virtual
// disk layer, caches read blocks, coalesces diff writes and flushes them back,
// and automatically remounts when the session disappears.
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
}

func main() {
	cfg := disklessAgentConfig{
		Addr: "127.0.0.1:19110", Diskless: "http://127.0.0.1:9105",
		CacheMB: 64, FlushInterval: config.Duration(time.Second),
		RetryCount: 3, RetryInterval: config.Duration(time.Second),
		RequestTimeout: config.Duration(15 * time.Second),
		AutoMount:      true, UnmountOnExit: true,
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
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go ag.Run(ctx)

	srv := &http.Server{Addr: cfg.Addr, Handler: ag.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[c-diskless] 监听 %s 失败: %v", cfg.Addr, err)
		}
	}()
	log.Printf("[c-diskless] %s 启动 监听=%s 无盘=%s 机位=%s 镜像=%s 缓存=%dMB 回写间隔=%s 自动挂载=%v",
		diskV.Version, cfg.Addr, cfg.Diskless, machineID, cfg.Image, cfg.CacheMB, time.Duration(cfg.FlushInterval), cfg.AutoMount)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[c-diskless] HTTP 服务关闭异常: %v", err)
	}
	ag.Shutdown(shutdownCtx)
	log.Printf("[c-diskless] 已退出")
}
