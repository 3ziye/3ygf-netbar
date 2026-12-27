package vmtest

import (
	"bytes"
	"testing"
)

func TestBootSectorStructure(t *testing.T) {
	sec := BootSector()
	if len(sec) != SectorSize {
		t.Fatalf("len = %d, want %d", len(sec), SectorSize)
	}
	if sec[510] != 0x55 || sec[511] != 0xAA {
		t.Fatalf("MBR signature = %02x %02x, want 55 aa", sec[510], sec[511])
	}

	// Marker 位置必须与 mov si 指令里的地址一致（0x7C00 + msgOffset）。
	if siImmediate() != loadAddr+msgOffset {
		t.Fatalf("mov si immediate = %#x, want %#x", siImmediate(), loadAddr+msgOffset)
	}
	if !bytes.HasPrefix(sec[msgOffset:], []byte(Marker+"\r\n\x00")) {
		t.Fatalf("message at %d = %q", msgOffset, sec[msgOffset:msgOffset+len(Marker)+3])
	}

	// 循环跳转与结束跳转的相对偏移必须落在机器码内部。
	lodsbAt := 19
	jmpLoopAt := 25
	if sec[jmpLoopAt] != 0xEB {
		t.Fatalf("jmp loop opcode = %#x", sec[jmpLoopAt])
	}
	if target := jmpLoopAt + 2 + int(int8(sec[jmpLoopAt+1])); target != lodsbAt {
		t.Fatalf("jmp target = %d, want %d", target, lodsbAt)
	}
	jzAt := 22
	doneAt := 27
	if sec[jzAt] != 0x74 {
		t.Fatalf("jz opcode = %#x", sec[jzAt])
	}
	if target := jzAt + 2 + int(int8(sec[jzAt+1])); target != doneAt {
		t.Fatalf("jz target = %d, want %d", target, doneAt)
	}

	// 结束段必须写 isa-debug-exit 端口并带固定退出值。
	if !bytes.Contains(sec[:msgOffset], []byte{0xBA, exitPort, 0x00}) {
		t.Fatalf("missing mov dx, %#x", exitPort)
	}
	if !bytes.Contains(sec[:msgOffset], []byte{0xB0, ExitValue, 0xEE}) {
		t.Fatalf("missing mov al, %#x; out dx, al", ExitValue)
	}
	if !bytes.Contains(sec[:msgOffset], []byte{0xBA, debugPort, 0x00}) {
		t.Fatalf("missing mov dx, %#x", debugPort)
	}
	// 偏移常量与实际机器码长度一致。
	if msgOffset != len(bootCode) {
		t.Fatalf("msgOffset = %d, len(bootCode) = %d", msgOffset, len(bootCode))
	}
}

func TestImage(t *testing.T) {
	img := Image(0)
	if len(img) != DefaultImageSize {
		t.Fatalf("default image len = %d, want %d", len(img), DefaultImageSize)
	}
	if !bytes.Equal(img[:SectorSize], BootSector()) {
		t.Fatalf("boot sector prefix mismatch")
	}
	if !bytes.Equal(img[SectorSize:], make([]byte, len(img)-SectorSize)) {
		t.Fatalf("tail of image is not zero-filled")
	}

	small := Image(512)
	if len(small) != 512 || !bytes.Equal(small, BootSector()) {
		t.Fatalf("512-byte image should equal boot sector")
	}
	if got := Image(10); len(got) != SectorSize {
		t.Fatalf("undersized image len = %d, want %d", len(got), SectorSize)
	}
	if ExitStatus != 33 {
		t.Fatalf("unexpected ExitStatus %d", ExitStatus)
	}
}
