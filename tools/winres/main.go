// Command winres 读取各 Go 程序自己 rc/ 资源目录里的 info.json（版本、版权、产品说明等），
// 生成带 VERSIONINFO 资源的 Windows COFF 目标文件（.syso），供 scripts/package.sh 放进 cmd/<程序>/
// 后由 go build 链接，使 exe 右键属性 → 详细信息可见版本号与版权信息。
// 每个工程的 rc 目录各自独立维护，本工具不内置任何统一的产品名、公司或版权默认值。
// 仅依赖标准库，不需要 Windows SDK / windres。
package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

// rcInfo 对应各工程 rc/info.json 的字段（与 Windows VERSIONINFO 字符串项对应）。
type rcInfo struct {
	Version          string `json:"version"`
	ProductName      string `json:"product-name"`
	FileDescription  string `json:"file-description"`
	CompanyName      string `json:"company-name"`
	LegalCopyright   string `json:"legal-copyright"`
	InternalName     string `json:"internal-name"`
	OriginalFilename string `json:"original-filename"`
}

// loadRC 读取 rc 资源目录（默认读取其中的 info.json）或直接的 info.json 文件路径。
func loadRC(path string) (rcInfo, error) {
	var info rcInfo
	fi, err := os.Stat(path)
	if err != nil {
		return info, fmt.Errorf("读取 rc 资源失败: %w", err)
	}
	file := path
	if fi.IsDir() {
		file = filepath.Join(path, "info.json")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return info, fmt.Errorf("读取 rc 资源失败: %w", err)
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("解析 %s 失败: %w", file, err)
	}
	info.Version = strings.TrimSpace(info.Version)
	info.ProductName = strings.TrimSpace(info.ProductName)
	info.FileDescription = strings.TrimSpace(info.FileDescription)
	info.CompanyName = strings.TrimSpace(info.CompanyName)
	info.LegalCopyright = strings.TrimSpace(info.LegalCopyright)
	info.InternalName = strings.TrimSpace(info.InternalName)
	info.OriginalFilename = strings.TrimSpace(info.OriginalFilename)
	if info.Version == "" || info.ProductName == "" {
		return info, fmt.Errorf("%s 缺少 version 或 product-name", file)
	}
	if info.InternalName == "" {
		info.InternalName = info.ProductName
	}
	return info, nil
}

func main() {
	out := flag.String("o", "", "输出 .syso 路径")
	arch := flag.String("arch", "amd64", "目标架构：amd64 / 386 / arm64")
	rc := flag.String("rc", "", "rc 资源目录（内含 info.json）或 info.json 路径")
	flag.Parse()
	if *out == "" || *rc == "" {
		fmt.Fprintln(os.Stderr, "用法: winres -o <file.syso> -rc <rc 资源目录|info.json> [-arch amd64|386|arm64]")
		os.Exit(2)
	}
	info, err := loadRC(*rc)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	machine, relocType, err := archInfo(*arch)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fixed, err := fixedVersion(info.Version)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	vi := buildVersionInfo(fixed, [][2]string{
		{"CompanyName", info.CompanyName},
		{"FileDescription", info.FileDescription},
		{"FileVersion", info.Version},
		{"InternalName", info.InternalName},
		{"LegalCopyright", info.LegalCopyright},
		{"OriginalFilename", info.OriginalFilename},
		{"ProductName", info.ProductName},
		{"ProductVersion", info.Version},
	})
	rsrc, relocOff := buildRsrc(vi)
	if err := os.WriteFile(*out, buildCOFF(machine, relocType, rsrc, relocOff), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写入失败:", err)
		os.Exit(1)
	}
}

// fixedVersion 把 "1.2.3"（或 1.2.3.4）解析成 VS_FIXEDFILEINFO 的四段版本，缺位补 0，忽略非数字后缀。
func fixedVersion(s string) ([4]uint16, error) {
	var v [4]uint16
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ".")
	n := 0
	for i, p := range parts {
		if i >= 4 {
			break
		}
		d := 0
		for d < len(p) && p[d] >= '0' && p[d] <= '9' {
			d++
		}
		if d == 0 {
			if i == 0 {
				return v, fmt.Errorf("版本号需以数字开头: %q", s)
			}
			break
		}
		val, err := strconv.Atoi(p[:d])
		if err != nil || val > 65535 {
			return v, fmt.Errorf("版本号字段超出 0-65535: %q", s)
		}
		v[i] = uint16(val)
		n++
	}
	if n == 0 {
		return v, fmt.Errorf("无效版本号: %q", s)
	}
	return v, nil
}

func align4(n int) int { return (n + 3) &^ 3 }

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2+2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return append(b, 0, 0)
}

// block 组装一个 VERSIONINFO 节点：6 字节头 + UTF-16 键 + 4 字节对齐的 Value + 子节点，整体 4 字节对齐。
func block(valueLen, typ uint16, key string, value []byte, children ...[]byte) []byte {
	b := make([]byte, 6, 64)
	b = append(b, utf16z(key)...)
	if len(value) > 0 {
		b = pad4(b)
		b = append(b, value...)
	}
	if len(children) > 0 {
		b = pad4(b)
		for _, c := range children {
			b = append(b, c...)
		}
	}
	b = pad4(b)
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], valueLen)
	binary.LittleEndian.PutUint16(b[4:], typ)
	return b
}

func buildVersionInfo(v [4]uint16, strs [][2]string) []byte {
	ms := uint32(v[0])<<16 | uint32(v[1])
	ls := uint32(v[2])<<16 | uint32(v[3])
	var fi []byte
	for _, w := range []uint32{
		0xFEEF04BD, // dwSignature
		0x00010000, // dwStrucVersion
		ms,         // dwFileVersionMS
		ls,         // dwFileVersionLS
		ms,         // dwProductVersionMS
		ls,         // dwProductVersionLS
		0x3F,       // dwFileFlagsMask
		0,          // dwFileFlags
		0x00040004, // dwFileOS: VOS_NT_WINDOWS32
		1,          // dwFileType: VFT_APP
		0, 0, 0,    // subtype, date MS, date LS
	} {
		fi = binary.LittleEndian.AppendUint32(fi, w)
	}
	var entries [][]byte
	for _, kv := range strs {
		if kv[1] == "" {
			continue
		}
		entries = append(entries, block(uint16(len(utf16.Encode([]rune(kv[1])))+1), 1, kv[0], utf16z(kv[1])))
	}
	table := block(0, 1, "040904B0", nil, entries...)
	sff := block(0, 1, "StringFileInfo", nil, table)
	tr := block(4, 0, "Translation", []byte{0x09, 0x04, 0xB0, 0x04}) // lang 0x0409, codepage 0x04B0
	vfi := block(0, 1, "VarFileInfo", nil, tr)
	return block(uint16(len(fi)), 0, "VS_VERSION_INFO", fi, sff, vfi)
}

// buildRsrc 生成 .rsrc 资源目录树：RT_VERSION(16) → ID 1 → 语言 0x0409 → 数据项 + 数据。
// 返回资源数据与数据项中 OffsetToData 字段的偏移（链接器需在此处做 ADDR32NB 重定位）。
func buildRsrc(vi []byte) (rsrc []byte, relocOff int) {
	const (
		offType      = 24
		offID        = 48
		offDataEntry = 72
		offData      = 88
	)
	b := make([]byte, offData)
	dir := func(off int, id, child uint32, subdir bool) {
		binary.LittleEndian.PutUint16(b[off+14:], 1) // NumberOfIdEntries
		binary.LittleEndian.PutUint32(b[off+16:], id)
		if subdir {
			child |= 0x80000000
		}
		binary.LittleEndian.PutUint32(b[off+20:], child)
	}
	dir(0, 16, offType, true)    // RT_VERSION
	dir(offType, 1, offID, true) // VS_VERSION_INFO
	dir(offID, 0x0409, offDataEntry, false)
	binary.LittleEndian.PutUint32(b[offDataEntry:], offData) // 段内偏移（重定位加数）
	binary.LittleEndian.PutUint32(b[offDataEntry+4:], uint32(len(vi)))
	b = append(b, vi...)
	return pad4(b), offDataEntry
}

func archInfo(arch string) (machine, relocType uint16, err error) {
	switch arch {
	case "amd64":
		return 0x8664, 0x0003, nil // IMAGE_REL_AMD64_ADDR32NB
	case "386":
		return 0x014c, 0x0007, nil // IMAGE_REL_I386_DIR32NB
	case "arm64":
		return 0xaa64, 0x0002, nil // IMAGE_REL_ARM64_ADDR32NB
	}
	return 0, 0, fmt.Errorf("不支持的架构: %s（可选 amd64 / 386 / arm64）", arch)
}

func buildCOFF(machine, relocType uint16, rsrc []byte, relocOff int) []byte {
	const (
		fileHdr = 20
		secHdr  = 40
		dataOff = fileHdr + secHdr
	)
	relOff := align4(dataOff + len(rsrc))
	symOff := align4(relOff + 10)
	out := make([]byte, 0, symOff+22)

	h := make([]byte, fileHdr)
	binary.LittleEndian.PutUint16(h[0:], machine)
	binary.LittleEndian.PutUint16(h[2:], 1) // NumberOfSections
	binary.LittleEndian.PutUint32(h[8:], uint32(symOff))
	binary.LittleEndian.PutUint32(h[12:], 1) // NumberOfSymbols
	out = append(out, h...)

	s := make([]byte, secHdr)
	copy(s[0:8], ".rsrc")
	binary.LittleEndian.PutUint32(s[8:], uint32(len(rsrc)))  // VirtualSize
	binary.LittleEndian.PutUint32(s[16:], uint32(len(rsrc))) // SizeOfRawData
	binary.LittleEndian.PutUint32(s[20:], dataOff)           // PointerToRawData
	binary.LittleEndian.PutUint32(s[24:], uint32(relOff))    // PointerToRelocations
	binary.LittleEndian.PutUint16(s[32:], 1)                 // NumberOfRelocations
	binary.LittleEndian.PutUint32(s[36:], 0x40000040)        // INITIALIZED_DATA | MEM_READ
	out = append(out, s...)

	out = append(out, rsrc...)
	for len(out) < relOff {
		out = append(out, 0)
	}
	r := make([]byte, 10)
	binary.LittleEndian.PutUint32(r[0:], uint32(relocOff))
	binary.LittleEndian.PutUint32(r[4:], 0) // SymbolTableIndex：.rsrc 段符号
	binary.LittleEndian.PutUint16(r[8:], relocType)
	out = append(out, r...)
	for len(out) < symOff {
		out = append(out, 0)
	}

	sym := make([]byte, 18+4) // 段符号 + 空字符串表（长度 0）
	copy(sym[0:8], ".rsrc")
	binary.LittleEndian.PutUint16(sym[12:], 1) // SectionNumber
	sym[16] = 3                                // IMAGE_SYM_CLASS_STATIC
	out = append(out, sym...)
	return out
}
