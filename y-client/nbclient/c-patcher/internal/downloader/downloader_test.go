package downloader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

)

func TestNewAndHandler(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "patches.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d, err := New(Config{
		NodeID: "node-1", PortalURL: "http://127.0.0.1:22000/", PeerAddr: ":23001",
		DataDir: dir, Store: store, Version: "0.5.0", Poll: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.cfg.PortalURL != "http://127.0.0.1:22000" || d.cfg.FileBaseURL != "http://127.0.0.1:22000" {
		t.Fatalf("URLs not normalized: %+v", d.cfg)
	}
	st := d.Status()
	if st.NodeID != "node-1" || st.Version != "0.5.0" || st.PeerAddr != ":23001" || !st.OK {
		t.Fatalf("unexpected status: %+v", st)
	}
	h := d.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	var body Status
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.NodeID != "node-1" {
		t.Fatalf("health: %d %s err=%v", rec.Code, rec.Body.String(), err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/patch/missing", nil))
	if rec.Code != 404 {
		t.Fatalf("expected 404 for uncached patch, got %d", rec.Code)
	}
	// 缓存命中：通过 cachedPath 写入内容后，P2P 端点应返回该内容
	cachePath := d.cachedPath("patch-1")
	if err := os.WriteFile(cachePath, []byte("zip-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/patch/patch-1", nil))
	if rec.Code != 200 || rec.Body.String() != "zip-bytes" || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("cached patch failed: %d %q", rec.Code, rec.Body.String())
	}
}

func TestPatchStoreAppliedLifecycle(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "patches.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := AppliedPatch{ID: "p1", Hash: "abc123", Code: "PATCH-1", AppliedAt: time.Now().UTC().Format(time.RFC3339)}
	if store.IsApplied(a.ID, a.Hash) {
		t.Fatal("patch should not be applied yet")
	}
	if err := store.MarkApplied(a); err != nil {
		t.Fatal(err)
	}
	if !store.IsApplied(a.ID, a.Hash) || store.IsApplied(a.ID, "other") {
		t.Fatal("applied check mismatch")
	}
	list, err := store.Applied()
	if err != nil || len(list) != 1 || list[0].ID != "p1" {
		t.Fatalf("applied list: %+v err=%v", list, err)
	}
}

func TestHelpers(t *testing.T) {
	if trimSlash("http://host///") != "http://host" {
		t.Fatal("trimSlash failed")
	}
	if sanitize("patch/../evil:1") != "patch____evil_1" {
		t.Fatalf("sanitize = %q", sanitize("patch/../evil:1"))
	}
	if checksum([]byte("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("checksum mismatch")
	}
	if keys := sortedKeys(map[string]int{"b": 1, "a": 2}); len(keys) != 2 || keys[0] != "a" || keys[1] != "b" {
		t.Fatalf("sortedKeys = %v", keys)
	}
}
