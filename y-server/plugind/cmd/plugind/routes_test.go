package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func doJSON(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRoutesHealthAndMetrics(t *testing.T) {
	srv := newServer(pluginConfig{Addr: ":22003", Portal: "http://127.0.0.1:22000"})
	h := srv.routes()
	if rec := doJSON(t, h, http.MethodGet, "/health", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("health: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/metrics", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `netbar_build_info{module="plugind"`) {
		t.Fatalf("metrics: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRoutesAdSlotsAndOverview(t *testing.T) {
	srv := newServer(pluginConfig{AdSlots: []adSlot{{ID: "s1", Status: "active"}}})
	h := srv.routes()
	if rec := doJSON(t, h, http.MethodPost, "/api/marketing/ad-slots", `{"id":"","status":"active"}`); rec.Code != 400 {
		t.Fatalf("missing id should be 400, got %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/marketing/ad-slots", `{"id":"s2","status":"active"}`); rec.Code != 200 {
		t.Fatalf("create s2: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/marketing/ad-slots", `{"id":"s1","status":"idle"}`); rec.Code != 200 {
		t.Fatalf("update s1: %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodGet, "/api/marketing/overview", "")
	var data struct {
		TotalSlots  int      `json:"total_slots"`
		ActiveSlots int      `json:"active_slots"`
		AdSlots     []adSlot `json:"ad_slots"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.TotalSlots != 2 || data.ActiveSlots != 1 {
		t.Fatalf("unexpected overview: %+v", data)
	}
}

func TestRoutesPatchesProxy(t *testing.T) {
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/patches/config" {
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"patches":[]}`))
	}))
	defer portal.Close()
	srv := newServer(pluginConfig{Portal: portal.URL})
	h := srv.routes()
	if rec := doJSON(t, h, http.MethodGet, "/api/patches/config", ""); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"patches":[]`)) {
		t.Fatalf("proxy failed: %d %s", rec.Code, rec.Body.String())
	}
	portal.Close()
	if rec := doJSON(t, h, http.MethodGet, "/api/patches/config", ""); rec.Code != 502 {
		t.Fatalf("expected 502 when upstream down, got %d", rec.Code)
	}
}
