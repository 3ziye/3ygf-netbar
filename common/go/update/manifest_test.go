package update

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testKeys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestSignVerifyAndTamper(t *testing.T) {
	pub, priv := testKeys(t)
	m := Manifest{
		Channel:   "stable",
		UpdatedAt: "2026-12-30T00:00:00Z",
		Releases: []Release{{
			Product: "c-ui", Version: "0.6.0", File: "c-ui-0.6.0-setup.exe",
			SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Size: 123,
		}},
	}
	if err := m.Sign(priv); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m)
	if _, err := Parse(raw, pub); err != nil {
		t.Fatalf("验签失败: %v", err)
	}
	// 修改任一字段后必须验签失败
	var tampered Manifest
	_ = json.Unmarshal(raw, &tampered)
	tampered.Releases[0].Version = "0.6.1"
	bad, _ := json.Marshal(tampered)
	if _, err := Parse(bad, pub); err == nil {
		t.Fatal("篡改清单后验签应失败")
	}
	// 换公钥同样失败
	otherPub, _ := testKeys(t)
	if _, err := Parse(raw, otherPub); err == nil {
		t.Fatal("错误公钥验签应失败")
	}
	if _, err := Parse([]byte(`{not-json`), pub); err == nil {
		t.Fatal("非法 JSON 应失败")
	}
	if got, err := ParsePublicKey(hex.EncodeToString(pub)); err != nil || !got.Equal(pub) {
		t.Fatalf("ParsePublicKey 失败: %v", err)
	}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		cur, latest string
		want        int
	}{
		{"0.5.0", "0.5.1", 1},
		{"0.5.0", "0.6.0", 1},
		{"0.5.0", "0.5.0", 0},
		{"v0.5.0", "0.5.0", 0},
		{"0.6.0", "0.5.9", -1},
		{"0.5.9", "0.5.10", 1},
		{"0.5.0", "0.5.0-rc.1", -1},
	}
	for _, c := range cases {
		if got := CompareVersion(c.cur, c.latest); got != c.want {
			t.Errorf("CompareVersion(%q,%q)=%d, want %d", c.cur, c.latest, got, c.want)
		}
	}
}

func TestChannelCheckDownloadAndVerify(t *testing.T) {
	pub, priv := testKeys(t)
	dir := t.TempDir()
	stable, err := ChannelDir(dir, "stable")
	if err != nil {
		t.Fatal(err)
	}
	filesDir := filepath.Join(stable, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("netbar signed installer payload")
	hash, size := HashBytes(payload)
	if err := os.WriteFile(filepath.Join(filesDir, "c-ui-0.6.0-setup.exe"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	m := Manifest{
		Channel: "stable",
		Releases: []Release{{
			Product: "c-ui", Version: "0.6.0", File: "c-ui-0.6.0-setup.exe",
			SHA256: hash, Size: size,
		}},
	}
	if err := m.Sign(priv); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(stable, "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(dir))
	defer srv.Close()

	r, err := Check(context.Background(), srv.Client(), srv.URL, "stable", "c-ui", "0.5.0", pub)
	if err != nil || r == nil {
		t.Fatalf("Check 失败: %v (r=%+v)", err, r)
	}
	if r.Version != "0.6.0" {
		t.Fatalf("Version = %s", r.Version)
	}
	if r, err := Check(context.Background(), srv.Client(), srv.URL, "stable", "c-ui", "0.6.0", pub); err != nil || r != nil {
		t.Fatalf("同版本不应有更新: r=%+v err=%v", r, err)
	}
	dest := filepath.Join(t.TempDir(), "installer.exe")
	if err := Download(context.Background(), srv.Client(), *r, dest); err != nil {
		t.Fatalf("Download 失败: %v", err)
	}
	if err := VerifyFile(dest, hash); err != nil {
		t.Fatalf("VerifyFile 失败: %v", err)
	}
	// 篡改下载清单中的哈希应导致下载校验失败
	bad := *r
	bad.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	if err := Download(context.Background(), srv.Client(), bad, dest+".bad"); err == nil {
		t.Fatal("哈希不匹配应拒绝安装包")
	}
	if _, err := os.Stat(dest + ".bad"); !os.IsNotExist(err) {
		t.Fatal("失败后应清理临时文件")
	}
	// 路径穿越必须被拦截
	resp, err := srv.Client().Get(srv.URL + "/api/desktop-updates/files/..%2Fmanifest.json")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("路径穿越请求不应返回 200")
	}
}
