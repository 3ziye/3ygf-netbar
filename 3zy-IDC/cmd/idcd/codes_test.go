package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"netbar-idc/internal/store"
)

func setupCodeTest(t *testing.T) string {
	t.Helper()
	s, err := store.Open(t.TempDir(), filepath.Join(t.TempDir(), "idcd.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	token := "test-token"
	if _, err := st.CreateSession(token, "admin", "admin", time.Hour); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return token
}

func call(t *testing.T, h http.HandlerFunc, method, path, body, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Admin-Token", token)
	}
	rr := httptest.NewRecorder()
	h(rr, req)
	out := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func TestBulkImportByCodeAndAudit(t *testing.T) {
	token := setupCodeTest(t)
	body := `{"resources":[
		{"code":"WEB-TEST01","kind":"game","name":"活动页","version":"1.0","category":"网吧游戏","target":"https://example.com","launch_type":"url"},
		{"code":"bad code","kind":"game","name":"非法编号","target":"https://example.com","launch_type":"url"},
		{"code":"GAME-FILE1","kind":"game","name":"文件资源","target":"https://example.com","launch_type":"url"}
	]}`
	// The first entry is a valid URL resource; the second has an invalid code;
	// the third is a URL entry with a GAME prefix, which is also accepted (prefix is informational).
	status, out := call(t, withAdmin(handleBulkImport), "POST", "/api/resources/bulk-import", body, token)
	if status != 200 || out["created"] != float64(2) || out["skipped"] != float64(1) {
		t.Fatalf("bulk import result: %d %+v", status, out)
	}
	status, out = call(t, handleResourcesByCode, "GET", "/api/resources/by-code?code=WEB-TEST01", "", "")
	if status != 200 || out["count"] != float64(1) {
		t.Fatalf("lookup by code: %d %+v", status, out)
	}
	resources := out["resources"].([]any)
	if resources[0].(map[string]any)["name"] != "活动页" {
		t.Fatalf("unexpected resource: %+v", resources[0])
	}
	status, out = call(t, withAdmin(handleCodeAudits), "GET", "/api/resources/code-audits?code=WEB-TEST01", "", token)
	if status != 200 || out["count"] != float64(1) {
		t.Fatalf("code audit: %d %+v", status, out)
	}
	audit := out["audits"].([]any)[0].(map[string]any)
	if audit["action"] != "bulk_import" || audit["operator"] != "admin" {
		t.Fatalf("unexpected audit entry: %+v", audit)
	}
	// Replaying the same import without overwrite must skip both valid entries.
	status, out = call(t, withAdmin(handleBulkImport), "POST", "/api/resources/bulk-import", body, token)
	if status != 200 || out["created"] != float64(0) {
		t.Fatalf("duplicate import must be skipped: %+v", out)
	}
	status, out = call(t, withAdmin(handleBulkImport), "POST", "/api/resources/bulk-import",
		`{"overwrite":true,"resources":[{"code":"WEB-TEST01","kind":"game","name":"活动页v2","version":"1.0","target":"https://example.com","launch_type":"url"}]}`, token)
	if status != 200 || out["created"] != float64(1) {
		t.Fatalf("overwrite import failed: %+v", out)
	}
	status, out = call(t, withAdmin(handleCodeAudits), "GET", "/api/resources/code-audits?code=WEB-TEST01", "", token)
	if status != 200 || out["count"] != float64(2) {
		t.Fatalf("audits should include both successful imports: %+v", out)
	}
}
