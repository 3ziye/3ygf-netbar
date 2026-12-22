package portal

// Special-resource auto-update: the IDC manifest lists enabled update packages
// (kind=package, with target idc/server/layer3/diskless/client/cashier). The portal downloads the
// package file through the normal resource sync, then installs the highest
// version per target under <updatesDir>/<target>/<version>/ and records it in
// <updatesDir>/state.json (never downgrades). Status()/Updates() expose the
// installed versions; portald reports them to IDC.

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"netbar-common/archive"
	"netbar-idc/protocol"
)

func (p *Portal) updatesStatePath() string { return filepath.Join(p.updatesDir, "state.json") }

// loadUpdates reads the installed package state from disk; a missing/corrupt file yields an empty map.
func (p *Portal) loadUpdates() map[string]protocol.TargetUpdate {
	out := map[string]protocol.TargetUpdate{}
	if data, err := os.ReadFile(p.updatesStatePath()); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	if out == nil {
		out = map[string]protocol.TargetUpdate{}
	}
	return out
}

func (p *Portal) saveUpdates(state map[string]protocol.TargetUpdate) error {
	if err := os.MkdirAll(p.updatesDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p.updatesStatePath(), data, 0o644)
}

// applyPackages installs newer packages from the manifest; it returns how many were applied.
func (p *Portal) applyPackages(m *protocol.Manifest) int {
	state := p.Updates()
	changed := false
	applied := 0
	for _, pkg := range m.Packages {
		if pkg.Target == "" || pkg.FileID == "" {
			continue
		}
		cur, ok := state[pkg.Target]
		if ok && cur.PackageID == pkg.ID && cur.Hash == pkg.Hash {
			continue
		}
		if ok && cur.Version != "" && compareVersion(pkg.Version, cur.Version) < 0 {
			continue // auto-update only moves forward
		}
		data, ok := p.LocalFile(pkg.FileID)
		if !ok {
			log.Printf("[update] %s 更新包 %s 尚未缓存，跳过", pkg.Target, pkg.ID)
			continue
		}
		target := safePathName(pkg.Target)
		ver := safePathName(pkg.Version)
		targetDir := filepath.Join(p.updatesDir, target)
		dir := filepath.Join(targetDir, ver)
		tmp := dir + ".tmp"
		if err := os.RemoveAll(tmp); err != nil {
			log.Printf("[update] 清理临时目录失败: %v", err)
			continue
		}
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			log.Printf("[update] 创建更新目录失败: %v", err)
			continue
		}
		// zip 包解压；其他文件（如 exe）原样落盘为 package.bin
		if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			if err := archive.Unzip(data, tmp); err != nil {
				log.Printf("[update] 解压 %s 失败: %v", pkg.ID, err)
				_ = os.RemoveAll(tmp)
				continue
			}
		} else if err := os.WriteFile(filepath.Join(tmp, "package.bin"), data, 0o644); err != nil {
			log.Printf("[update] 写入 %s 失败: %v", pkg.ID, err)
			_ = os.RemoveAll(tmp)
			continue
		}
		_ = os.RemoveAll(dir)
		if err := os.Rename(tmp, dir); err != nil {
			log.Printf("[update] 安装 %s 失败: %v", pkg.ID, err)
			_ = os.RemoveAll(tmp)
			continue
		}
		// Keep only the active version directory per target.
		if entries, err := os.ReadDir(targetDir); err == nil {
			for _, e := range entries {
				if e.IsDir() && e.Name() != ver {
					_ = os.RemoveAll(filepath.Join(targetDir, e.Name()))
				}
			}
		}
		state[pkg.Target] = protocol.TargetUpdate{
			Version: pkg.Version, PackageID: pkg.ID, Name: pkg.Name, Hash: pkg.Hash,
			Dir: path.Join(target, ver), UpdatedAt: time.Now().Format(time.RFC3339),
		}
		applied++
		changed = true
		log.Printf("[update] %s 自动更新到 %s（%s）", pkg.Target, pkg.Version, pkg.ID)
	}
	if changed {
		if err := p.saveUpdates(state); err != nil {
			log.Printf("[update] 保存更新状态失败: %v", err)
		}
		p.mu.Lock()
		p.updates = state
		p.mu.Unlock()
	}
	return applied
}

// safePathName limits a target/version string to characters safe for one path segment.
func safePathName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
	if s == "" || s == "." || s == ".." {
		return "pkg"
	}
	return s
}

// compareVersion compares dot-separated versions numerically ("1.10.0" > "1.9.0"); non-numeric parts compare as strings.
func compareVersion(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := "0", "0"
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x == "" {
			x = "0"
		}
		if y == "" {
			y = "0"
		}
		nx, ex := strconv.Atoi(x)
		ny, ey := strconv.Atoi(y)
		if ex == nil && ey == nil {
			if nx != ny {
				if nx < ny {
					return -1
				}
				return 1
			}
			continue
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
