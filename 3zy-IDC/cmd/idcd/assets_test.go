package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHandleSpiderAsset verifies that the /assets/* route serves a locally
// downloaded spider image with the right Content-Type, and that both the
// resource-ref form (leading "spider-assets/") and the bare form resolve to
// the same file under output/spider-assets.
func TestHandleSpiderAsset(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)

	gif := append([]byte("GIF89a"), make([]byte, 120)...)
	rel := filepath.Join("output", "spider-assets", "17yoo", "assets", "休闲", "3681.gif")
	if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rel, gif, 0o644); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /assets/{path...}", handleSpiderAsset)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	for _, tc := range []struct {
		name, url string
	}{
		{"resource ref form", "/assets/spider-assets/17yoo/assets/%E4%BC%91%E9%97%B2/3681.gif"},
		{"bare form", "/assets/17yoo/assets/%E4%BC%91%E9%97%B2/3681.gif"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Get(srv.URL + tc.url)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/gif") {
				t.Errorf("Content-Type = %q", ct)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if len(body) != len(gif) {
				t.Errorf("body length = %d, want %d", len(body), len(gif))
			}
		})
	}

	resp, err := http.Get(srv.URL + "/assets/spider-assets/17yoo/assets/missing.gif")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing asset status = %d", resp.StatusCode)
	}
}

// TestHandleSpiderAssetTraversal guards against ".." escaping the assets root.
// The handler is called directly to bypass ServeMux's own path cleaning.
func TestHandleSpiderAssetTraversal(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)

	secret := filepath.Join(tmp, "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		"../../secret.txt",
		"..\\..\\secret.txt",
		"/etc/passwd",
		"spider-assets/../../secret.txt",
	} {
		req := httptest.NewRequest(http.MethodGet, "/assets/x", nil)
		req.SetPathValue("path", bad)
		rec := httptest.NewRecorder()
		handleSpiderAsset(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("path %q: status = %d, want 404", bad, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "TOP-SECRET") {
			t.Errorf("path %q: 目录穿越泄露了文件", bad)
		}
	}
}
