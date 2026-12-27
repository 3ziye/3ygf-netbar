package main

import (
	"flag"
	"fmt"
	"os"

	"disklessd/internal/vmtest"
)

func main() {
	out := flag.String("out", "", "输出探针镜像路径（必填）")
	size := flag.Int64("size", vmtest.DefaultImageSize, "镜像大小（字节，最小 512）")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "用法：vmprobe -out <镜像路径> [-size 字节]")
		os.Exit(2)
	}
	img := vmtest.Image(*size)
	if err := os.WriteFile(*out, img, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入 %s 失败: %v\n", *out, err)
		os.Exit(1)
	}
	fmt.Printf("%s: %d 字节（引导探针 512 字节，调试口 0xE9 标记 %s，QEMU 退出码 %d）\n",
		*out, len(img), vmtest.Marker, vmtest.ExitStatus)
}
