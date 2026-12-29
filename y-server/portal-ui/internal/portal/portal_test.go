package portal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"y-IDC/protocol"
)

func TestOfflineFallbackUsesCachedManifest(t *testing.T) {
	manifest := protocol.Manifest{
		Resources: []protocol.Resource{
			{ID: "web-1", Kind: protocol.KindGame, Name: "离线游戏", LaunchType: protocol.LaunchURL, Target: "https://example.com"},
		},
	}
	idc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/manifest" {
			_ = json.NewEncoder(w).Encode(manifest)
			return
		}
		http.NotFound(w, r)
	}))
	cache := t.TempDir()
	p, err := New(idc.URL, filepath.Join(cache, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sync(); err != nil {
		t.Fatal(err)
	}
	if p.Offline() {
		t.Fatal("initial sync must be online")
	}
	idc.Close()

	// 模拟 portal-ui 重启且 IDC 不可达：应从本地清单快照恢复菜单与资源。
	p2, err := New("http://127.0.0.1:1", filepath.Join(cache, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if p2.Offline() {
		t.Fatal("cached manifest on startup should be served without offline flag")
	}
	if _, err := p2.Sync(); err == nil {
		t.Fatal("sync against dead IDC must fail")
	}
	if !p2.Offline() {
		t.Fatal("offline flag must be set after failed sync")
	}
	boot := p2.Boot("zh-CN")
	if len(boot.Games) != 1 || boot.Games[0].Name != "离线游戏" {
		t.Fatalf("offline boot lost games: %+v", boot.Games)
	}
	if p2.Status()["offline"] != true {
		t.Fatalf("status must report offline: %v", p2.Status())
	}
}

func TestLocalFileRejectsTraversal(t *testing.T) {
	p, err := New("http://127.0.0.1:1", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "..", "../secret", "a/b", `a\b`, "a..b"} {
		if _, ok := p.LocalFile(id); ok {
			t.Fatalf("path traversal must be rejected: %q", id)
		}
	}
}
