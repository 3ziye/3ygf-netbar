package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type recorded struct {
	Method string
	Path   string
	Query  string
	Body   map[string]any
}

func setup(t *testing.T) (*httptest.Server, *[]recorded, *sync.Mutex) {
	t.Helper()
	verifier = newVerificationStore(10 * 60 * 1000000000) // 10 minutes
	var mu sync.Mutex
	calls := &[]recorded{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		*calls = append(*calls, recorded{r.Method, r.URL.Path, r.URL.RawQuery, body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/identity":
			_, _ = w.Write([]byte(`{"ok":true,"log":{"id":"A-1","verified":true}}`))
		case r.URL.Path == "/api/members":
			_, _ = w.Write([]byte(`{"member":{"account":"u001","balance":50}}`))
		case strings.HasSuffix(r.URL.Path, "/recharge"):
			_, _ = w.Write([]byte(`{"ok":true,"member":{"balance":50,"reference":"MT-1"},"renewal":{"extended":1}}`))
		case r.URL.Path == "/api/checkin":
			_, _ = w.Write([]byte(`{"ok":true,"session":{"session_id":"S-1"}}`))
		case r.URL.Path == "/api/sessions":
			_, _ = w.Write([]byte(`[{"session_id":"S-1","machine_id":"A01","account":"u001","charged":0.5}]`))
		case r.URL.Path == "/api/machines":
			_, _ = w.Write([]byte(`[{"id":"A01","status":"online"}]`))
		case r.URL.Path == "/api/agent/events":
			_, _ = w.Write([]byte(`{"events":[{"id":"evt-1","machine_id":"A01","type":"call","payload":"{\"message\":\"请送水\"}","created_at":"2026-12-24T10:00:00Z"}]}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	cashierdURL = fake.URL
	t.Cleanup(func() { fake.Close() })
	return fake, calls, &mu
}

func postJSON(t *testing.T, h http.Handler, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Operator", "tester")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	out := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func TestVerifyThenCardIssuance(t *testing.T) {
	_, calls, mu := setup(t)
	h := newMux()
	idNumber := "110101199001011234"
	status, out := postJSON(t, h, "/api/verify", `{"machine_id":"A01","account":"u001","real_name":"张三","id_number":"`+idNumber+`"}`)
	if status != 200 || out["verification_token"] == nil {
		t.Fatalf("verify failed: %d %+v", status, out)
	}
	token, _ := out["verification_token"].(string)
	mu.Lock()
	verifyCall := (*calls)[0]
	mu.Unlock()
	if verifyCall.Path != "/api/identity" || verifyCall.Body["id_number"] != idNumber {
		t.Fatalf("identity was not forwarded to cashierd: %+v", verifyCall)
	}
	status, out = postJSON(t, h, "/api/cards", `{"account":"u001","name":"张三"}`)
	if status != 403 {
		t.Fatalf("card without verification must be blocked, got %d %+v", status, out)
	}
	body, _ := json.Marshal(map[string]any{"account": "u001", "name": "张三", "initial_balance": 50, "verification_token": token})
	status, out = postJSON(t, h, "/api/cards", string(body))
	if status != 200 || out["ok"] != true {
		t.Fatalf("card issuance failed: %d %+v", status, out)
	}
	status, _ = postJSON(t, h, "/api/cards", string(body))
	if status != 403 {
		t.Fatalf("verification token must be single-use, got %d", status)
	}
	mu.Lock()
	paths := []string{}
	for _, c := range *calls {
		paths = append(paths, c.Path)
	}
	mu.Unlock()
	if !strings.Contains(strings.Join(paths, ","), "/api/members") ||
		!strings.Contains(strings.Join(paths, ","), "/recharge") {
		t.Fatalf("card flow did not call member + recharge proxies: %v", paths)
	}
}

func TestVerificationFailureBlocksIssuance(t *testing.T) {
	setup(t)
	h := newMux()
	status, out := postJSON(t, h, "/api/verify", `{"machine_id":"A01","account":"u001","id_number":"110101199001011234","verified":false}`)
	if status != 403 {
		t.Fatalf("failed verification must be blocked: %d %+v", status, out)
	}
}

func TestRechargeAndStateUseCashierd(t *testing.T) {
	_, calls, _ := setup(t)
	h := newMux()
	status, out := postJSON(t, h, "/api/recharge", `{"account":"u001","amount":50,"memo":"前台"}`)
	if status != 200 {
		t.Fatalf("recharge failed: %d %+v", status, out)
	}
	mu, _ := map[string]any{}, 0
	_ = mu
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/state?machine_id=A01&account=u001", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "S-1") {
		t.Fatalf("state aggregation failed: %d %s", rr.Code, rr.Body.String())
	}
	_ = calls
}

func TestCallsAndBillingComeFromCashierd(t *testing.T) {
	_, calls, mu := setup(t)
	h := newMux()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/calls", nil))
	if rr.Code != 200 {
		t.Fatalf("calls proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	var out struct {
		Calls []struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"calls"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if len(out.Calls) != 1 || out.Calls[0].ID != "evt-1" || out.Calls[0].Message != "请送水" {
		t.Fatalf("call event not parsed (payload as JSON string): %+v", out)
	}
	// 计费查询走 cashierd 原生会话接口
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/billing?machine_id=A01", nil))
	mu.Lock()
	last := (*calls)[len(*calls)-1]
	mu.Unlock()
	if last.Path != "/api/session" || last.Query != "machine_id=A01" {
		t.Fatalf("billing query did not hit cashierd /api/session: %+v", last)
	}
}

func TestP1ProxiesAndCallAck(t *testing.T) {
	_, calls, mu := setup(t)
	h := newMux()
	status, out := postJSON(t, h, "/api/checkout", `{"machine_id":"A01","payment_method":"cash","discount":2,"credit":1,"memo":"m","operator":"tester"}`)
	if status != 200 {
		t.Fatalf("checkout proxy failed: %d %+v", status, out)
	}
	mu.Lock()
	last := (*calls)[len(*calls)-1]
	mu.Unlock()
	if last.Path != "/api/checkout" ||
		last.Body["payment_method"] != "cash" || last.Body["discount"] != float64(2) || last.Body["credit"] != float64(1) {
		t.Fatalf("checkout settlement fields not forwarded: %+v", last)
	}
	// orders proxy keeps query filters
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/orders?kind=checkout&status=paid", nil))
	if rr.Code != 200 {
		t.Fatalf("orders proxy: %d %s", rr.Code, rr.Body.String())
	}
	mu.Lock()
	for _, c := range *calls {
		if c.Path == "/api/orders" && c.Query == "kind=checkout&status=paid" {
			mu.Unlock()
			goto okOrders
		}
	}
	mu.Unlock()
	t.Fatalf("orders proxy did not forward filters: %+v", *calls)
okOrders:
	// call acknowledgement answers ok but nothing is persisted locally
	status, out = postJSON(t, h, "/api/calls/evt-1/ack", `{"status":"handled","operator":"tester"}`)
	if status != 200 || out["ok"] != true {
		t.Fatalf("call ack failed: %d %+v", status, out)
	}
}
