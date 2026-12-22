package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"netbar-common/httpclient"
	"netbar-server/internal/portal"
)

func TestCashierGateAndProxy(t *testing.T) {
	module := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"path":"` + r.URL.Path + `"}`))
	}))
	defer module.Close()
	client := httpclient.NoProxy(2 * time.Second)

	h := cashierGate("s3cret", func(w http.ResponseWriter, r *http.Request) {
		proxyRequest(w, r, module.URL+r.URL.Path, client)
	})
	rr := httptest.NewRecorder()
	h(rr, httptest.NewRequest("GET", "/api/cashier/session?machine_id=A01", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("missing token must be rejected: %d %s", rr.Code, rr.Body.String())
	}
	req := httptest.NewRequest("GET", "/api/cashier/session?machine_id=A01", nil)
	req.Header.Set("X-Cashier-Token", "s3cret")
	rr = httptest.NewRecorder()
	h(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"ok":true`) {
		t.Fatalf("proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	out := map[string]any{}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out["path"] != "/api/cashier/session" {
		t.Fatalf("unexpected proxy response: %s %v", rr.Body.String(), err)
	}
	// An unconfigured secret disables the cashier API instead of leaving it open to the LAN.
	open := cashierGate("", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	rr = httptest.NewRecorder()
	open(rr, httptest.NewRequest("GET", "/api/cashier/session", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("empty secret must disable the cashier API: %d", rr.Code)
	}
}

func TestBootForGroupShape(t *testing.T) {
	p, err := portal.New("http://127.0.0.1:1", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	full := p.Boot("zh-CN")
	if full.Group != nil {
		t.Fatalf("full bootstrap must not carry a group: %+v", full.Group)
	}
	group := map[string]any{"id": "GRP-1", "name": "group", "disk_image": "img-a"}
	filtered := p.BootForGroup("zh-CN", []string{"missing-game"}, group)
	if filtered.Group == nil || filtered.Group["id"] != "GRP-1" {
		t.Fatalf("group field missing from filtered bootstrap: %+v", filtered.Group)
	}
	if len(filtered.Games) != 0 || len(filtered.Menu) != 0 || len(filtered.Categories) != 0 {
		t.Fatalf("unknown game IDs must produce empty lists: %+v", filtered)
	}
}
