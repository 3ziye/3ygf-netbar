//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("winsvc 仅用于 Windows 主机（在 Linux/macOS 上可用 Docker Compose 或 systemd 部署）")
}
