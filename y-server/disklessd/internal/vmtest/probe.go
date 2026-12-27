// Package vmtest 提供无盘虚拟机测试用的最小可引导探针镜像。
//
// 探针是一个 512 字节的 x86 实模式引导扇区：从 disklessd 的 iSCSI target
// 启动后，把 Marker 写到 QEMU isa-debugcon 端口（0xE9，对应 -chardev 文件），
// 再写 isa-debug-exit 端口（0xF4）让 QEMU 以固定退出码结束。这样无需真实
// 操作系统或串口驱动，就能验证"虚拟机固件 → 磁盘读取 → 代码执行"整条链路。
package vmtest

import "encoding/binary"

const (
	// Marker 是引导探针输出到调试口的成功标记。
	Marker = "NETBAR-DISKLESS-BOOT-OK"
	// ExitValue 写入 isa-debug-exit 端口的值。
	ExitValue = 0x10
	// ExitStatus 是 QEMU 的退出码：(ExitValue << 1) | 1 = 33。
	ExitStatus = (ExitValue << 1) | 1
	// SectorSize 是引导扇区与镜像扇区大小。
	SectorSize = 512
	// DefaultImageSize 是探针镜像默认大小（1 MiB）。
	DefaultImageSize = 1 << 20

	loadAddr  = 0x7C00
	debugPort = 0xE9
	exitPort  = 0xF4

	// msgOffset 是 Marker 在引导扇区内的偏移（bootCode 之后）。
	msgOffset = 36
)

// bootCode 是 16 位实模式机器码（装载到 0x7C00）：
//
//	cli; cld; xor ax,ax; mov ds,ax; mov es,ax; mov ss,ax; mov sp,0x7C00
//	mov si, msg; mov dx, 0xE9
//	loop: lodsb; test al,al; jz done; out dx,al; jmp loop
//	done: mov dx, 0xF4; mov al, 0x10; out dx, al; hlt; jmp $
var bootCode = []byte{
	0xFA,       // cli
	0xFC,       // cld
	0x31, 0xC0, // xor ax, ax
	0x8E, 0xD8, // mov ds, ax
	0x8E, 0xC0, // mov es, ax
	0x8E, 0xD0, // mov ss, ax
	0xBC, 0x00, 0x7C, // mov sp, 0x7C00
	0xBE, 0x24, 0x7C, // mov si, 0x7C24 (msg)
	0xBA, 0xE9, 0x00, // mov dx, 0xE9 (isa-debugcon)
	0xAC,       // loop: lodsb
	0x84, 0xC0, // test al, al
	0x74, 0x03, // jz done (next=24, target=27)
	0xEE,       // out dx, al
	0xEB, 0xF8, // jmp loop (next=27, target=19)
	0xBA, 0xF4, 0x00, // done: mov dx, 0xF4 (isa-debug-exit)
	0xB0, 0x10, // mov al, 0x10
	0xEE,       // out dx, al
	0xF4,       // hlt
	0xEB, 0xFE, // jmp $
}

// BootSector 返回 512 字节的探针引导扇区：机器码 + Marker\r\n\0 + MBR 签名。
func BootSector() []byte {
	sec := make([]byte, SectorSize)
	copy(sec, bootCode)
	copy(sec[msgOffset:], Marker)
	sec[msgOffset+len(Marker)] = '\r'
	sec[msgOffset+len(Marker)+1] = '\n'
	sec[msgOffset+len(Marker)+2] = 0
	sec[SectorSize-2] = 0x55
	sec[SectorSize-1] = 0xAA
	return sec
}

// Image 返回总大小为 size 字节的探针镜像：首扇区为 BootSector，其余为零。
// size <= 0 时使用 DefaultImageSize，最小为 SectorSize。
func Image(size int64) []byte {
	if size <= 0 {
		size = DefaultImageSize
	}
	if size < SectorSize {
		size = SectorSize
	}
	img := make([]byte, size)
	copy(img, BootSector())
	return img
}

// siImmediate 返回 mov si 指令里写入的绝对地址（测试用）。
func siImmediate() uint16 {
	return binary.LittleEndian.Uint16(bootCode[14:16])
}
