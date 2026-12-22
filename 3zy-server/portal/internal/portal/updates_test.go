package portal

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"netbar-idc/protocol"
)

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "1.10.0", -1}, {"1.10.0", "1.9.0", 1}, {"v1.2", "1.2.0", 0},
		{"2.0.0", "2.0.0", 0}, {"1.0.0-beta", "1.0.0-alpha", 1}, {"", "0", 0},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func zipBytes(t *testing.T, name, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestApplyPackagesUpgradeNoDowngrade(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "cache")
	updatesDir := filepath.Join(tmp, "updates")
	p, err := New("http://idc.invalid", cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	p.SetUpdatesDir(updatesDir)

	writeCache := func(id string, data []byte) {
		if err := os.WriteFile(filepath.Join(cacheDir, id), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkg := func(id, target, ver, fileID, hash string) protocol.PackageRecord {
		return protocol.PackageRecord{ID: id, Name: id, Target: target, Version: ver, FileID: fileID, Hash: hash, Enabled: true}
	}

	// 1. Install a zip package for the client target.
	writeCache("f1", zipBytes(t, "client.exe", "v1"))
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-client-1", "client", "1.0.0", "f1", "h1")}}); n != 1 {
		t.Fatalf("applied=%d want 1", n)
	}
	if got := p.Updates()["client"]; got.Version != "1.0.0" || got.PackageID != "pkg-client-1" || got.Dir != "client/1.0.0" {
		t.Fatalf("unexpected state: %+v", got)
	}
	if data, err := os.ReadFile(filepath.Join(updatesDir, "client", "1.0.0", "client.exe")); err != nil || string(data) != "v1" {
		t.Fatalf("extracted file: %q err=%v", data, err)
	}

	// 2. Same package again is a no-op.
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-client-1", "client", "1.0.0", "f1", "h1")}}); n != 0 {
		t.Fatalf("re-apply applied=%d want 0", n)
	}

	// 3. Newer version replaces the old version directory.
	writeCache("f2", zipBytes(t, "client.exe", "v2"))
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-client-2", "client", "1.2.0", "f2", "h2")}}); n != 1 {
		t.Fatalf("upgrade applied=%d want 1", n)
	}
	if _, err := os.Stat(filepath.Join(updatesDir, "client", "1.0.0")); !os.IsNotExist(err) {
		t.Fatalf("old version dir should be removed: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(updatesDir, "client", "1.2.0", "client.exe")); err != nil || string(data) != "v2" {
		t.Fatalf("upgraded file: %q err=%v", data, err)
	}

	// 4. Older version with different hash never downgrades.
	writeCache("f3", zipBytes(t, "client.exe", "v0"))
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-client-0", "client", "0.9.0", "f3", "h3")}}); n != 0 {
		t.Fatalf("downgrade applied=%d want 0", n)
	}
	if got := p.Updates()["client"]; got.Version != "1.2.0" {
		t.Fatalf("downgraded: %+v", got)
	}

	// 5. Non-zip package lands as package.bin on its own target.
	writeCache("f4", []byte("MZ-raw-binary"))
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-cashier-1", "cashier", "2.0.0", "f4", "h4")}}); n != 1 {
		t.Fatalf("cashier applied=%d want 1", n)
	}
	if data, err := os.ReadFile(filepath.Join(updatesDir, "cashier", "2.0.0", "package.bin")); err != nil || string(data) != "MZ-raw-binary" {
		t.Fatalf("raw package: %q err=%v", data, err)
	}

	// 6. Uncached file is skipped without touching state.
	if n := p.applyPackages(&protocol.Manifest{Packages: []protocol.PackageRecord{pkg("pkg-server-1", "server", "1.0.0", "missing", "hx")}}); n != 0 {
		t.Fatalf("missing cache applied=%d want 0", n)
	}

	// 7. State persists across restart and shows up in Status().
	p2, err := New("http://idc.invalid", cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	p2.SetVersion("1.0.0")
	upd := p2.Updates()
	if upd["client"].Version != "1.2.0" || upd["cashier"].Version != "2.0.0" {
		t.Fatalf("reloaded state: %+v", upd)
	}
	if p2.Status()["version"] != "1.0.0" {
		t.Fatalf("status version: %v", p2.Status()["version"])
	}
}
