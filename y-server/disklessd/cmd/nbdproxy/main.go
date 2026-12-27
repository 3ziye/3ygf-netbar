// nbdproxy 把 disklessd 的 iSCSI target（LUN 0）通过内置 NBD 服务导出给 QEMU。
//
// Windows 官方 QEMU 不带 libiscsi，无法直接使用 driver=iscsi / iscsi:// URL；
// 本工具以 iSCSI 发起端（initiator IQN 末尾即机位 ID）登录 disklessd，把 SCSI
// READ/WRITE/SYNCHRONIZE CACHE 映射成 NBD，供虚拟机测试脚本用 QEMU 内置 NBD
// 客户端挂载并启动。
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"disklessd/internal/vmtest"
	"netbar-common/iscsi/iscsitest"
)

type iscsiBackend struct {
	cl        *iscsitest.Client
	size      int64
	blockSize int64
}

func openISCSI(portal, target, initiator string, timeout time.Duration) (*iscsiBackend, error) {
	cl, err := iscsitest.Dial(portal, iscsitest.Options{
		InitiatorName: initiator,
		TargetName:    target,
		Timeout:       timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("iSCSI 登录 %s 失败: %w", portal, err)
	}
	last, bs, err := cl.ReadCapacity10()
	if err != nil {
		_ = cl.Close()
		return nil, fmt.Errorf("READ CAPACITY 失败: %w", err)
	}
	if bs == 0 {
		bs = 512
	}
	return &iscsiBackend{cl: cl, size: int64(last+1) * int64(bs), blockSize: int64(bs)}, nil
}

func (b *iscsiBackend) Size() int64 { return b.size }

func (b *iscsiBackend) readBlocks(block uint32, blocks int) ([]byte, error) {
	out := make([]byte, 0, blocks*int(b.blockSize))
	for blocks > 0 {
		n := blocks
		if n > 256 { // 每次 READ(10) 最多 128 KiB
			n = 256
		}
		data, err := b.cl.Read10(block, uint16(n))
		if err != nil {
			return nil, err
		}
		if len(data) != n*int(b.blockSize) {
			return nil, fmt.Errorf("READ(10) 长度不符: %d != %d", len(data), n*int(b.blockSize))
		}
		out = append(out, data...)
		block += uint32(n)
		blocks -= n
	}
	return out, nil
}

func (b *iscsiBackend) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || off+int64(len(p)) > b.size {
		return 0, fmt.Errorf("读取越界 off=%d len=%d size=%d", off, len(p), b.size)
	}
	bs := b.blockSize
	start := off / bs
	end := (off + int64(len(p)) + bs - 1) / bs
	if start > int64(^uint32(0)) {
		return 0, fmt.Errorf("LBA 超出范围")
	}
	buf, err := b.readBlocks(uint32(start), int(end-start))
	if err != nil {
		return 0, err
	}
	n := copy(p, buf[off-start*bs:])
	return n, nil
}

func (b *iscsiBackend) writeBlocks(lba uint32, data []byte) error {
	bs := int(b.blockSize)
	for len(data) > 0 {
		n := len(data)
		if n > 128*bs { // 每次 WRITE(10) 最多 64 KiB
			n = 128 * bs
		}
		if err := b.cl.Write10(lba, data[:n], false); err != nil {
			return err
		}
		data = data[n:]
		lba += uint32(n / bs)
	}
	return nil
}

func (b *iscsiBackend) WriteAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || off+int64(len(p)) > b.size {
		return 0, fmt.Errorf("写入越界 off=%d len=%d size=%d", off, len(p), b.size)
	}
	bs := b.blockSize
	if off%bs == 0 && int64(len(p))%bs == 0 {
		if off/bs > int64(^uint32(0)) {
			return 0, fmt.Errorf("LBA 超出范围")
		}
		if err := b.writeBlocks(uint32(off/bs), p); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	start := off / bs
	end := (off + int64(len(p)) + bs - 1) / bs
	buf, err := b.readBlocks(uint32(start), int(end-start))
	if err != nil {
		return 0, err
	}
	copy(buf[off-start*bs:], p)
	if err := b.writeBlocks(uint32(start), buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (b *iscsiBackend) Flush() error { return b.cl.SyncCache() }

func (b *iscsiBackend) Close() error {
	_ = b.cl.Logout()
	return b.cl.Close()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "NBD 监听地址")
	portal := flag.String("portal", "", "disklessd iSCSI 地址（host:port）")
	target := flag.String("target", "iqn.2024-01.netbar:diskless", "iSCSI 目标 IQN")
	initiator := flag.String("initiator", "", "iSCSI 发起端 IQN（末尾为机位 ID）")
	addrFile := flag.String("addr-file", "", "把实际监听地址写入该文件（可选）")
	timeout := flag.Duration("timeout", 10*time.Second, "iSCSI 连接/IO 超时")
	flag.Parse()
	if strings.TrimSpace(*portal) == "" || strings.TrimSpace(*initiator) == "" {
		fmt.Fprintln(os.Stderr, "用法：nbdproxy -portal 127.0.0.1:13270 -initiator iqn.2024-01.netbar:VM-PC-01 [-addr 127.0.0.1:0] [-addr-file 路径]")
		os.Exit(2)
	}

	backend, err := openISCSI(*portal, *target, *initiator, *timeout)
	if err != nil {
		log.Printf("[nbdproxy] %v", err)
		os.Exit(1)
	}
	defer backend.Close()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Printf("[nbdproxy] 监听 %s 失败: %v", *addr, err)
		os.Exit(1)
	}
	defer ln.Close()
	actual := ln.Addr().String()
	if *addrFile != "" {
		if err := os.WriteFile(*addrFile, []byte(actual+"\n"), 0o644); err != nil {
			log.Printf("[nbdproxy] 写地址文件 %s 失败: %v", *addrFile, err)
			os.Exit(1)
		}
	}
	log.Printf("[nbdproxy] NBD 监听 %s（iSCSI %s target=%s initiator=%s size=%d）", actual, *portal, *target, *initiator, backend.Size())

	conn, err := ln.Accept()
	if err != nil {
		log.Printf("[nbdproxy] 接受连接失败: %v", err)
		os.Exit(1)
	}
	if err := vmtest.ServeNBD(conn, backend); err != nil && !errorsIsClosed(err) {
		log.Printf("[nbdproxy] NBD 服务结束: %v", err)
		os.Exit(1)
	}
	log.Printf("[nbdproxy] 客户端已断开")
}

func errorsIsClosed(err error) bool {
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}
