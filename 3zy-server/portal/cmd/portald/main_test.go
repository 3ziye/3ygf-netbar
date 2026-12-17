package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"netbar-common/httpclient"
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
	// Empty secret disables the gate (backwards-compatible local development).
	open := cashierGate("", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	rr = httptest.NewRecorder()
	open(rr, httptest.NewRequest("GET", "/api/cashier/session", nil))
	if rr.Code != 204 {
		t.Fatalf("empty secret should allow local access: %d", rr.Code)
	}
}
