package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"y-client-cashier/internal/store"
)

type recorded struct {
	Method string
	Path   string
	Query  string
	Body   map[string]any
	Token  string
}

func setup(t *testing.T) (*httptest.Server, *[]recorded, *sync.Mutex) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "cashier.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	sharedSecret = "test-secret"
	verifier = newVerificationStore(10 * 60 * 1000000000) // 10 minutes
	var mu sync.Mutex
	calls := &[]recorded{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		*calls = append(*calls, recorded{r.Method, r.URL.Path, r.URL.RawQuery, body, r.Header.Get("X-Cashier-Token")})
		mu.Unlock()
		if r.Header.Get("X-Cashier-Token") != "test-secret" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/cashier/identity":
			_, _ = w.Write([]byte(`{"ok":true,"log":{"id":"A-1","verified":true}}`))
		case r.URL.Path == "/api/cashier/member":
			_, _ = w.Write([]byte(`{"ok":true,"member":{"account":"u001","balance":0}}`))
		case strings.HasSuffix(r.URL.Path, "/recharge"):
			_, _ = w.Write([]byte(`{"ok":true,"member":{"balance":50,"reference":"MT-1"},"renewal":{"extended":1}}`))
		case r.URL.Path == "/api/cashier/checkin":
			_, _ = w.Write([]byte(`{"ok":true,"session":{"session_id":"S-1"}}`))
		case r.URL.Path == "/api/cashier/sessions":
			_, _ = w.Write([]byte(`[{"session_id":"S-1","machine_id":"A01","account":"u001","charged":0.5}]`))
		case r.URL.Path == "/api/cashier/machines":
			_, _ = w.Write([]byte(`[{"id":"A01","status":"online"}]`))
		case r.URL.Path == "/api/cashier/products":
			_, _ = w.Write([]byte(`[{"id":"drink-cola","price":5}]`))
		case r.URL.Path == "/api/member":
			_, _ = w.Write([]byte(`{"member":{"account":"u001","balance":50}}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	portalURL = fake.URL
	t.Cleanup(func() { fake.Close(); _ = s.Close() })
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
	if verifyCall.Path != "/api/cashier/identity" || verifyCall.Body["id_number"] != idNumber || verifyCall.Token != "test-secret" {
		t.Fatalf("identity was not forwarded through portald: %+v", verifyCall)
	}
	// No ID number may be persisted in the cashier's own operation log.
	ops, err := st.Operations()
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(ops)
	if bytes.Contains(blob, []byte(idNumber)) {
		t.Fatalf("ID number leaked into local operation log: %s", blob)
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
	if !strings.Contains(strings.Join(paths, ","), "/api/cashier/member") ||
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

func TestRechargeAndStateUsePortaldProxy(t *testing.T) {
	_, calls, mu := setup(t)
	h := newMux()
	status, out := postJSON(t, h, "/api/recharge", `{"account":"u001","amount":50,"memo":"前台"}`)
	if status != 200 {
		t.Fatalf("recharge failed: %d %+v", status, out)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/state?machine_id=A01&account=u001", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "S-1") {
		t.Fatalf("state aggregation failed: %d %s", rr.Code, rr.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	for _, c := range *calls {
		if c.Token != "test-secret" {
			t.Fatalf("request to portald is missing the shared secret: %+v", c)
		}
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
	if last.Path != "/api/cashier/checkout" || last.Token != "test-secret" ||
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
		if c.Path == "/api/cashier/orders" && c.Query == "kind=checkout&status=paid" {
			mu.Unlock()
			goto okOrders
		}
	}
	mu.Unlock()
	t.Fatalf("orders proxy did not forward filters: %+v", *calls)
okOrders:
	// call acknowledgement is persisted locally
	status, out = postJSON(t, h, "/api/calls/evt-1/ack", `{"status":"handled","operator":"tester"}`)
	if status != 200 || out["ok"] != true {
		t.Fatalf("call ack failed: %d %+v", status, out)
	}
	acks, err := st.CallAcks()
	if err != nil || acks["evt-1"]["status"] != "handled" || acks["evt-1"]["operator"] != "tester" {
		t.Fatalf("call ack not stored: %+v %v", acks, err)
	}
}
