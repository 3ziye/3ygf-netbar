// desktop-update 查询桌面端签名更新通道、下载并校验安装包，可按需静默安装。
//
// 用法：
//
//	desktop-update -product c-ui -version 0.5.0 -idc http://127.0.0.1:21000
//	desktop-update -product c-ui -version 0.5.0 -download C:\tmp\c-ui-setup.exe -apply
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"netbar-common/update"
)

// defaultPublicKey 是仓库随附的演示公钥（生产发布建议用 -pub 或 NETBAR_UPDATE_PUB_KEY 覆盖，
// 私钥由发布方保管在 CI Secret 中，不进入仓库）。
const defaultPublicKey = "0095d59ee9f96f2b19febe23b4ec10637fb792d1c41e038792ff8df71a7860c9"

type result struct {
	Update  bool   `json:"update"`
	Product string `json:"product"`
	Version string `json:"version,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	URL     string `json:"url,omitempty"`
	File    string `json:"file,omitempty"`
}

func main() {
	idc := flag.String("idc", envOr("NETBAR_IDC_URL", "http://127.0.0.1:21000"), "IDC 更新通道基地址")
	channel := flag.String("channel", "stable", "更新通道名")
	product := flag.String("product", "", "产品名：c-ui / cashier-ui / portal-ui / netbar-server")
	current := flag.String("version", "", "当前安装版本（x.y.z）")
	pub := flag.String("pub", envOr("NETBAR_UPDATE_PUB_KEY", defaultPublicKey), "公钥文件或十六进制公钥")
	download := flag.String("download", "", "下载并校验安装包到指定路径")
	apply := flag.Bool("apply", false, "校验通过后执行安装包（默认静默参数 /S）")
	installArgs := flag.String("install-args", "/S", "传给安装程序的参数（空格分隔）")
	timeout := flag.Duration("timeout", 10*time.Minute, "检查与下载总超时")
	flag.Parse()

	if *product == "" || *current == "" {
		fmt.Fprintln(os.Stderr, "错误：需要 -product 与 -version")
		os.Exit(1)
	}
	if *apply && *download == "" {
		fmt.Fprintln(os.Stderr, "错误：-apply 需要同时指定 -download")
		os.Exit(1)
	}
	pubKey, err := update.ParsePublicKey(*pub)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：解析公钥失败: %v\n", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	client := &http.Client{Timeout: 60 * time.Second}
	rel, err := update.Check(ctx, client, *idc, *channel, *product, *current, pubKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：检查更新失败: %v\n", err)
		os.Exit(1)
	}
	if rel == nil {
		out, _ := json.Marshal(result{Product: *product})
		fmt.Println(string(out))
		return
	}
	out, _ := json.Marshal(result{
		Update: true, Product: rel.Product, Version: rel.Version,
		SHA256: rel.SHA256, URL: rel.URL, File: rel.File,
	})
	fmt.Println(string(out))

	if *download != "" {
		if err := update.Download(ctx, client, *rel, *download); err != nil {
			fmt.Fprintf(os.Stderr, "错误：下载或校验安装包失败: %v\n", err)
			os.Exit(1)
		}
		if err := update.VerifyFile(*download, rel.SHA256); err != nil {
			fmt.Fprintf(os.Stderr, "错误：安装包校验失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("已下载并校验安装包: %s（%s）\n", *download, rel.Version)
	}
	if *apply {
		if runtime.GOOS != "windows" || !strings.HasSuffix(strings.ToLower(*download), ".exe") {
			fmt.Fprintln(os.Stderr, "提示：当前环境不是 Windows 或安装包非 .exe，跳过执行安装")
			return
		}
		args := strings.Fields(*installArgs)
		cmd := exec.CommandContext(ctx, *download, args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "错误：执行安装程序失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("安装程序已执行")
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
