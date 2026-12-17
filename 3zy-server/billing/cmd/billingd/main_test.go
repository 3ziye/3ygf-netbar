package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"netbar-billing/internal/store"
)

func httpCall(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	out := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func TestBillingHTTPFlow(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "billing.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	defer s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pricing-rules", handleUpsertPricingRule)
	mux.HandleFunc("GET /api/rules", handleRules)
	mux.HandleFunc("POST /api/checkin", handleCheckin)
	mux.HandleFunc("POST /api/sessions/{id}/switch", handleSwitch)
	mux.HandleFunc("POST /api/session/renew", handleRenew)

	status, out := httpCall(t, mux, "POST", "/api/pricing-rules",
		`{"id":"vip","name":"会员价","scope":"member","match":"vip","hourly_price":3,"daily_cap":10,"priority":5}`)
	if status != 200 {
		t.Fatalf("add rule: %d %+v", status, out)
	}
	status, out = httpCall(t, mux, "POST", "/api/checkin",
		`{"machine_id":"A01","account":"u1","balance":20,"member_level":"vip"}`)
	if status != 200 {
		t.Fatalf("checkin: %d %+v", status, out)
	}
	sess := out["session"].(map[string]any)
	if sess["hourly_price"] != float64(3) || sess["rate_rule_id"] != "vip" {
		t.Fatalf("rate not locked from rule: %+v", sess)
	}
	status, out = httpCall(t, mux, "POST", "/api/sessions/"+sess["session_id"].(string)+"/switch",
		`{"new_machine_id":"A02"}`)
	if status != 200 {
		t.Fatalf("switch: %d %+v", status, out)
	}
	next := out["session"].(map[string]any)
	if next["machine_id"] != "A02" || next["from_machine_id"] != "A01" {
		t.Fatalf("unexpected switched session: %+v", next)
	}
	status, out = httpCall(t, mux, "POST", "/api/session/renew",
		`{"account":"u1","amount":20,"reference":"MT-HTTP-1"}`)
	if status != 200 || out["extended"] != float64(1) {
		t.Fatalf("renew: %d %+v", status, out)
	}
	status, out = httpCall(t, mux, "POST", "/api/session/renew",
		`{"account":"u1","amount":20,"reference":"MT-HTTP-1"}`)
	if status != 200 || out["duplicate"] != true {
		t.Fatalf("duplicate renew: %d %+v", status, out)
	}
	status, out = httpCall(t, mux, "GET", "/api/rules", "")
	if status != 200 || len(out["pricing_rules"].([]any)) != 1 {
		t.Fatalf("rules listing: %d %+v", status, out)
	}
}

func TestPricingRuleValidation(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "billing.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	defer s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pricing-rules", handleUpsertPricingRule)
	status, out := httpCall(t, mux, "POST", "/api/pricing-rules",
		`{"id":"bad","name":"bad","scope":"time","match":"noon","hourly_price":5}`)
	if status != 400 {
		t.Fatalf("invalid window must be rejected: %d %+v", status, out)
	}
	status, out = httpCall(t, mux, "POST", "/api/pricing-rules",
		`{"id":"night","name":"夜间","scope":"time","match":"22:00-06:00","hourly_price":4}`)
	if status != 200 {
		t.Fatalf("valid window must be accepted: %d %+v", status, out)
	}
}
