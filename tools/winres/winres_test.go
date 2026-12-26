package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestFixedVersion(t *testing.T) {
	cases := map[string][4]uint16{
		"1.2.3":       {1, 2, 3, 0},
		"2.0.0":       {2, 0, 0, 0},
		"1.2.3.4":     {1, 2, 3, 4},
		"10.20.30-rc": {10, 20, 30, 0},
	}
	for in, want := range cases {
		got, err := fixedVersion(in)
		if err != nil || got != want {
			t.Errorf("fixedVersion(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "1.70000.0"} {
		if _, err := fixedVersion(bad); err == nil {
			t.Errorf("fixedVersion(%q) 应报错", bad)
		}
	}
}

type blockView struct {
	key      string
	valLen   uint16
	typ      uint16
	value    []byte
	children []blockView
}

// parseBlock 按 VERSIONINFO 布局解析一个节点（typ=1 文本值长度单位是 WCHAR，否则是字节）。
func parseBlock(t *testing.T, b []byte) blockView {
	t.Helper()
	if len(b) < 6 {
		t.Fatalf("块太短: %d", len(b))
	}
	view := blockView{valLen: binary.LittleEndian.Uint16(b[2:]), typ: binary.LittleEndian.Uint16(b[4:])}
	if int(binary.LittleEndian.Uint16(b[0:])) != len(b) {
		t.Fatalf("wLength=%d 与实际 %d 不符", binary.LittleEndian.Uint16(b[0:]), len(b))
	}
	var u []uint16
	pos := 6
	for {
		if pos+2 > len(b) {
			t.Fatalf("键未以 NUL 结尾")
		}
		c := binary.LittleEndian.Uint16(b[pos:])
		pos += 2
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	view.key = string(utf16.Decode(u))
	pos = align4(pos)
	if view.valLen > 0 {
		n := int(view.valLen)
		if view.typ == 1 {
			n *= 2
		}
		if pos+n > len(b) {
			t.Fatalf("%s: 值越界", view.key)
		}
		view.value = b[pos : pos+n]
		pos = align4(pos + n)
	}
	for pos < len(b) {
		if pos+6 > len(b) {
			t.Fatalf("%s: 子块头越界", view.key)
		}
		n := int(binary.LittleEndian.Uint16(b[pos:]))
		view.children = append(view.children, parseBlock(t, b[pos:pos+n]))
		pos += n
	}
	return view
}

func TestVersionInfoLayout(t *testing.T) {
	v := [4]uint16{1, 2, 3, 0}
	vi := buildVersionInfo(v, [][2]string{
		{"CompanyName", "测试公司"},
		{"FileDescription", "测试程序"},
		{"FileVersion", "1.2.3"},
		{"ProductName", "NetBarTest"},
		{"ProductVersion", "1.2.3"},
	})
	top := parseBlock(t, vi)
	if top.key != "VS_VERSION_INFO" || top.valLen != 52 || top.typ != 0 {
		t.Fatalf("顶层节点异常: %+v", top)
	}
	// VS_FIXEDFILEINFO：签名 0xFEEF04BD，FileVersion 1.2 / 3.0
	if got := binary.LittleEndian.Uint32(top.value[0:]); got != 0xFEEF04BD {
		t.Errorf("dwSignature=%#x", got)
	}
	if ms, ls := binary.LittleEndian.Uint32(top.value[8:]), binary.LittleEndian.Uint32(top.value[12:]); ms != 0x00010002 || ls != 0x00030000 {
		t.Errorf("FileVersion = %#x.%#x", ms, ls)
	}
	if len(top.children) != 2 || top.children[0].key != "StringFileInfo" || top.children[1].key != "VarFileInfo" {
		t.Fatalf("子节点异常: %+v", top.children)
	}
	table := top.children[0].children[0]
	if table.key != "040904B0" {
		t.Fatalf("StringTable 键: %q", table.key)
	}
	got := map[string]string{}
	for _, s := range table.children {
		got[s.key] = strings.TrimRight(string(utf16.Decode(bytesToWords(s.value))), "\x00")
	}
	for k, want := range map[string]string{"CompanyName": "测试公司", "FileVersion": "1.2.3", "ProductName": "NetBarTest", "ProductVersion": "1.2.3"} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	tr := top.children[1].children[0]
	if tr.key != "Translation" || tr.valLen != 4 || !bytes.Equal(tr.value, []byte{0x09, 0x04, 0xB0, 0x04}) {
		t.Errorf("Translation 节点异常: %+v", tr)
	}
}

func bytesToWords(b []byte) []uint16 {
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return w
}

func TestSysoIsValidCOFF(t *testing.T) {
	vi := buildVersionInfo([4]uint16{1, 0, 0, 0}, [][2]string{{"FileVersion", "1.0.0"}})
	rsrc, relocOff := buildRsrc(vi)
	for _, tc := range []struct {
		arch      string
		machine   uint16
		relocType uint16
	}{{"amd64", 0x8664, 0x0003}, {"386", 0x014c, 0x0007}, {"arm64", 0xaa64, 0x0002}} {
		machine, relocType, err := archInfo(tc.arch)
		if err != nil || machine != tc.machine || relocType != tc.relocType {
			t.Fatalf("archInfo(%s) = %#x, %#x, %v", tc.arch, machine, relocType, err)
		}
		p := filepath.Join(t.TempDir(), "res_"+tc.arch+".syso")
		if err := os.WriteFile(p, buildCOFF(machine, relocType, rsrc, relocOff), 0o644); err != nil {
			t.Fatal(err)
		}
		f, err := pe.Open(p)
		if err != nil {
			t.Fatalf("%s: pe.Open: %v", tc.arch, err)
		}
		if len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" || f.Sections[0].NumberOfRelocations != 1 {
			t.Fatalf("%s: 段异常: %+v", tc.arch, f.Sections)
		}
		data, err := f.Sections[0].Data()
		if err != nil {
			t.Fatal(err)
		}
		// 根目录：1 个 ID 项 RT_VERSION(16)，指向 0x80000000|24
		if id, off := binary.LittleEndian.Uint32(data[16:]), binary.LittleEndian.Uint32(data[20:]); id != 16 || off != 0x80000000|24 {
			t.Errorf("%s: 根目录项 id=%d off=%#x", tc.arch, id, off)
		}
		// 数据项：Size = len(versioninfo)，OffsetToData 初值 = 数据在 .rsrc 内的偏移（重定位加数）
		if size, off := binary.LittleEndian.Uint32(data[relocOff+4:]), binary.LittleEndian.Uint32(data[relocOff:]); int(size) != len(vi) || int(off) != relocOff+16 {
			t.Errorf("%s: 数据项 off=%d size=%d (relocOff=%d vi=%d)", tc.arch, off, size, relocOff, len(vi))
		}
		if len(f.COFFSymbols) != 1 || string(bytes.TrimRight(f.COFFSymbols[0].Name[:], "\x00")) != ".rsrc" || f.COFFSymbols[0].SectionNumber != 1 {
			t.Errorf("%s: COFF 符号异常: %+v", tc.arch, f.COFFSymbols)
		}
		f.Close()
	}
}

func TestLoadRCFromDirAndFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{
  "version": "1.2.3",
  "product-name": "测试程序",
  "file-description": "用于测试的说明",
  "company-name": "测试公司",
  "legal-copyright": "Copyright © 测试",
  "original-filename": "demo.exe"
}`
	file := filepath.Join(dir, "info.json")
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, file} {
		info, err := loadRC(path)
		if err != nil {
			t.Fatalf("loadRC(%q): %v", path, err)
		}
		if info.Version != "1.2.3" || info.ProductName != "测试程序" || info.FileDescription != "用于测试的说明" ||
			info.CompanyName != "测试公司" || info.LegalCopyright != "Copyright © 测试" ||
			info.InternalName != "测试程序" || info.OriginalFilename != "demo.exe" {
			t.Fatalf("loadRC(%q) 字段异常: %+v", path, info)
		}
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"product-name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRC(bad); err == nil {
		t.Fatal("缺少 version 应报错")
	}
}
