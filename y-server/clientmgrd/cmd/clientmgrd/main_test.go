package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"clientmgrd/internal/store"
)

func request(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNewMuxMachineHeartbeatAndCommands(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "clientmgrd.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := newMux(s)

	if rec := request(t, h, http.MethodGet, "/health", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"module":"clientmgrd"`) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(t, h, http.MethodGet, "/metrics", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `netbar_build_info{module="clientmgrd"`) {
		t.Fatalf("metrics: %d", rec.Code)
	}
	if rec := request(t, h, http.MethodPost, "/api/machines/heartbeat", `{}`); rec.Code != 400 {
		t.Fatalf("empty heartbeat should be 400, got %d", rec.Code)
	}
	if rec := request(t, h, http.MethodPost, "/api/machines/heartbeat", `{"machine_id":"A01","ip":"127.0.0.1","version":"0.5.0"}`); rec.Code != 200 {
		t.Fatalf("heartbeat failed: %d %s", rec.Code, rec.Body.String())
	}
	rec := request(t, h, http.MethodGet, "/api/machines", "")
	var machines []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &machines); err != nil || len(machines) != 1 || machines[0]["id"] != "A01" {
		t.Fatalf("machines: %s err=%v", rec.Body.String(), err)
	}
	if rec := request(t, h, http.MethodPost, "/api/commands", `{"machine_id":"A01","action":"reboot"}`); rec.Code != 200 {
		t.Fatalf("create command: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(t, h, http.MethodGet, "/api/commands", ""); rec.Code != 400 {
		t.Fatalf("commands without filter should be 400, got %d", rec.Code)
	}
	if rec := request(t, h, http.MethodGet, "/api/commands?machine_id=A01", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"reboot"`) {
		t.Fatalf("commands list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(t, h, http.MethodGet, "/api/commands/stats", ""); rec.Code != 200 {
		t.Fatalf("commands stats: %d %s", rec.Code, rec.Body.String())
	}
}
