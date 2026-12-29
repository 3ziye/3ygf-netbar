// disklessd 无盘服务（Go 实现）。
//
// 职责：母盘只读共享 + 每顾客机独立差分回写 + 秒级还原 + 机位授权，
// 并提供完整的无盘引导链路：
//   - HTTP 块协议与 c-diskless 代理（:22005）
//   - iSCSI target（TCP :3260），iPXE sanboot 与系统 iSCSI 发起端可直接挂载本机位差分盘
//   - PXE/iPXE 引导：ProxyDHCP（UDP :67）、TFTP 固件分发（UDP :69）、HTTP 引导脚本
//
// 挂载会话前反向调用 portal-ui /api/diskless/auth?machine_id= 校验机位授权；
// 配置来自同目录或当前目录的 disklessd.json（-config 可指定其他路径）。
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"netbar-common/config"
	"netbar-common/httpx"
	disklessver "disklessd"
	"disklessd/internal/boot"
	"disklessd/internal/server"
)

type disklessConfig struct {
	Addr       string `json:"addr"`
	Portal     string `json:"portal"`
	Data       string `json:"data"`
	Chunk      int64  `json:"chunk"`
	StrictAuth bool   `json:"strict-auth"`

	IscsiAddr            string `json:"iscsi-addr"`
	IscsiIQN             string `json:"iscsi-iqn"`
	IscsiInitiatorPrefix string `json:"iscsi-initiator-prefix"`
	IscsiImage           string `json:"iscsi-image"`
	IscsiCHAPUser        string            `json:"iscsi-chap-user"`
	IscsiCHAPSecret      string            `json:"iscsi-chap-secret"`
	MachineImages        map[string]string `json:"machine-images"`

	PXEAddr           string `json:"pxe-addr"`
	TFTPAddr          string `json:"tftp-addr"`
	BootDir           string `json:"boot-dir"`
	BootHTTP          string `json:"boot-http"`
	BootBIOSFile      string `json:"boot-bios-file"`
	BootEFIFile       string `json:"boot-efi-file"`
	BootMachinePrefix string `json:"boot-machine-prefix"`
}

func portOf(addr string, def int) int {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			return n
		}
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(addr), ":")); err == nil && n > 0 {
		return n
	}
	return def
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 disklessd.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg disklessConfig
	if err := config.Defaults("disklessd", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("disklessd", *configPath, "disklessd.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "disklessd.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	srv, err := server.New(cfg.Data, cfg.Portal, cfg.StrictAuth, cfg.Chunk)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	srv.SetVersion(disklessver.Version)
	mux := http.NewServeMux()
	httpx.RegisterMetrics(mux, "disklessd", disklessver.Version)
	srv.Register(mux)

	bootSrv := boot.New(boot.Config{
		ProxyDHCPAddr:   cfg.PXEAddr,
		TFTPAddr:        cfg.TFTPAddr,
		BootDir:         cfg.BootDir,
		BIOSFile:        cfg.BootBIOSFile,
		EFIFile:         cfg.BootEFIFile,
		HTTPBase:        cfg.BootHTTP,
		HTTPPort:        strconv.Itoa(portOf(cfg.Addr, 22005)),
		IQN:             cfg.IscsiIQN,
		IscsiPort:       portOf(cfg.IscsiAddr, 3260),
		InitiatorPrefix: cfg.IscsiInitiatorPrefix,
		CHAPUser:        cfg.IscsiCHAPUser,
		CHAPSecret:      cfg.IscsiCHAPSecret,
		MachinePrefix:   cfg.BootMachinePrefix,
		Logf:            log.Printf,
	})
	if cfg.BootDir != "" {
		_ = os.MkdirAll(cfg.BootDir, 0o755)
	}
	bootSrv.Register(mux)
	srv.SetProtocolInfo(cfg.IscsiAddr, cfg.IscsiIQN, cfg.PXEAddr, cfg.TFTPAddr, bootSrv.HTTPBase())
	srv.SetMachineImages(cfg.MachineImages)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bootSrv.Start(ctx)
	if strings.TrimSpace(cfg.IscsiAddr) != "" {
		go func() {
			if err := srv.ServeISCSI(ctx, server.ISCSIOptions{
				Addr:            cfg.IscsiAddr,
				IQN:             cfg.IscsiIQN,
				InitiatorPrefix: cfg.IscsiInitiatorPrefix,
				Image:           cfg.IscsiImage,
				CHAPUser:        cfg.IscsiCHAPUser,
				CHAPSecret:      cfg.IscsiCHAPSecret,
				Logf:            log.Printf,
			}); err != nil && ctx.Err() == nil {
				log.Printf("[disklessd] iSCSI 服务异常（HTTP 仍可用）: %v", err)
			}
		}()
	}

	log.Printf("disklessd %s 监听 %s（portal=%s data=%s chunk=%dMB strict-auth=%v iSCSI=%s iqn=%s ProxyDHCP=%s TFTP=%s boot-http=%s boot-dir=%s）",
		disklessver.Version, cfg.Addr, cfg.Portal, cfg.Data, cfg.Chunk, cfg.StrictAuth,
		cfg.IscsiAddr, cfg.IscsiIQN, cfg.PXEAddr, cfg.TFTPAddr, bootSrv.HTTPBase(), cfg.BootDir)

	httpSrv := &http.Server{Addr: cfg.Addr, Handler: httpx.Wrap("disklessd", mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 监听失败: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[disklessd] HTTP 关闭异常: %v", err)
	}
	log.Printf("[disklessd] 已退出")
}
