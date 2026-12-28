package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"y-IDC/protocol"
)

func multipartUpload(t *testing.T, fields map[string]string, fileName string, fileBody []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileName != "" {
		fw, err := mw.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(fileBody); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/resources", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	handleUpload(rr, req)
	return rr
}

func TestUploadDesktopGamePlatform(t *testing.T) {
	setupCodeTest(t)

	// Desktop game upload with an explicit (alias) platform.
	rr := multipartUpload(t, map[string]string{
		"kind": "game", "name": "扫雷", "version": "0.2.0", "category": "网吧游戏",
		"code": "GAME-MINESWEEPER", "platform": "Windows", "launch_type": "file",
	}, "minesweeper.zip", []byte("fake-zip-bytes"))
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload desktop game = %d body=%s", rr.Code, rr.Body.String())
	}
	var res protocol.Resource
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Platform != protocol.PlatformWindows || res.LaunchType != protocol.LaunchFile {
		t.Fatalf("uploaded resource: platform=%q launch_type=%q, want windows/file", res.Platform, res.LaunchType)
	}

	// The package manifest delivered to store nodes carries platform.
	cfgRR := httptest.NewRecorder()
	handleGamePackageConfig(cfgRR, httptest.NewRequest("GET", "/api/game-packages/config", nil))
	var cfg protocol.GamePackageConfig
	if err := json.Unmarshal(cfgRR.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Packages) != 1 || cfg.Packages[0].Platform != protocol.PlatformWindows || cfg.Packages[0].Name != "扫雷" {
		t.Fatalf("package manifest: %+v", cfg.Packages)
	}

	// PATCH updates platform (macos alias normalizes to mac).
	patch := func(body string) int {
		req := httptest.NewRequest("PATCH", "/api/resources/"+res.ID, strings.NewReader(body))
		req.SetPathValue("id", res.ID)
		rec := httptest.NewRecorder()
		handleUpdateMeta(rec, req)
		return rec.Code
	}
	if code := patch(`{"platform":"macos"}`); code != http.StatusOK {
		t.Fatalf("patch platform = %d", code)
	}
	got, _, err := st.Get(res.ID)
	if err != nil || got.Platform != protocol.PlatformMac {
		t.Fatalf("after patch: %+v err=%v", got, err)
	}
	// Empty platform in PATCH must keep the existing value.
	if code := patch(`{"platform":""}`); code != http.StatusOK {
		t.Fatalf("patch empty platform = %d", code)
	}
	got, _, err = st.Get(res.ID)
	if err != nil || got.Platform != protocol.PlatformMac {
		t.Fatalf("empty patch overwrote platform: %+v err=%v", got, err)
	}

	// Unknown platform falls back to windows for desktop games.
	rr = multipartUpload(t, map[string]string{
		"kind": "game", "name": "未知平台游戏", "version": "1", "platform": "beos", "launch_type": "file",
	}, "unknown.zip", []byte("data"))
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload unknown platform = %d body=%s", rr.Code, rr.Body.String())
	}
	var res2 protocol.Resource
	_ = json.Unmarshal(rr.Body.Bytes(), &res2)
	if res2.Platform != protocol.PlatformWindows {
		t.Fatalf("unknown platform fallback = %q, want windows", res2.Platform)
	}

	// Web entry keeps its explicit platform but is excluded from the package manifest.
	rr = multipartUpload(t, map[string]string{
		"kind": "game", "name": "网页游戏", "version": "1", "platform": "linux",
		"launch_type": "url", "target": "https://example.com/play",
	}, "", nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload url = %d body=%s", rr.Code, rr.Body.String())
	}
	var web protocol.Resource
	_ = json.Unmarshal(rr.Body.Bytes(), &web)
	if web.Platform != protocol.PlatformLinux {
		t.Fatalf("url entry platform = %q, want linux", web.Platform)
	}
	cfgRR = httptest.NewRecorder()
	handleGamePackageConfig(cfgRR, httptest.NewRequest("GET", "/api/game-packages/config", nil))
	cfg = protocol.GamePackageConfig{}
	_ = json.Unmarshal(cfgRR.Body.Bytes(), &cfg)
	for _, p := range cfg.Packages {
		if p.ID == web.ID {
			t.Fatalf("url entry must not be in package manifest: %+v", p)
		}
	}
}
