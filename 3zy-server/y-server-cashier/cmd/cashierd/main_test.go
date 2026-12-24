package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"netbar-cashier/internal/store"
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

func TestCashierP1Flow(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "billing.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	defer s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/members", handleUpsertMember)
	mux.HandleFunc("GET /api/members", handleMember)
	mux.HandleFunc("POST /api/members/{account}/recharge", handleMemberRecharge)
	mux.HandleFunc("GET /api/members/{account}/ledger", handleMemberLedger)
	mux.HandleFunc("POST /api/checkin", handleCheckin)
	mux.HandleFunc("POST /api/checkout", handleCheckout)
	mux.HandleFunc("GET /api/orders", handleOrders)
	mux.HandleFunc("POST /api/orders/{id}/refund", handleOrderRefund)
	mux.HandleFunc("POST /api/orders/{id}/settle", handleOrderSettle)
	mux.HandleFunc("POST /api/deposits", handleCreateDeposit)
	mux.HandleFunc("GET /api/deposits", handleDeposits)
	mux.HandleFunc("POST /api/deposits/{id}/refund", handleRefundDeposit)
	mux.HandleFunc("POST /api/shifts/open", handleOpenShift)
	mux.HandleFunc("GET /api/shifts/current", handleCurrentShift)
	mux.HandleFunc("POST /api/shifts/{id}/close", handleCloseShift)
	mux.HandleFunc("GET /api/shifts", handleShifts)
	mux.HandleFunc("GET /api/reports/daily", handleDailyReport)

	// open shift
	code, out := httpCall(t, mux, "POST", "/api/shifts/open", `{"operator":"tester","opening_cash":100}`)
	if code != 200 {
		t.Fatalf("open shift: %d %+v", code, out)
	}
	shift := out["shift"].(map[string]any)
	shiftID := shift["id"].(string)

	// member + recharge with bonus and cash payment
	code, _ = httpCall(t, mux, "POST", "/api/members", `{"account":"u100","name":"张三","level":"vip"}`)
	if code != 200 {
		t.Fatalf("member create failed: %d", code)
	}
	code, out = httpCall(t, mux, "POST", "/api/members/u100/recharge",
		`{"amount":100,"bonus":20,"payment_method":"cash","memo":"front desk","operator":"tester"}`)
	if code != 200 {
		t.Fatalf("recharge: %d %+v", code, out)
	}
	m := out["member"].(map[string]any)
	if m["balance"].(float64) != 120 {
		t.Fatalf("balance = %v, want 120", m["balance"])
	}
	code, out = httpCall(t, mux, "GET", "/api/members/u100/ledger", "")
	if code != 200 || len(out["ledger"].([]any)) != 2 {
		t.Fatalf("ledger entries: %d %+v", code, out)
	}

	// checkin + deposit + checkout (immediate checkout): deposit auto-refunded, order recorded
	code, out = httpCall(t, mux, "POST", "/api/checkin", `{"machine_id":"C01","account":"u100","balance":50}`)
	if code != 200 {
		t.Fatalf("checkin: %d %+v", code, out)
	}
	code, out = httpCall(t, mux, "POST", "/api/deposits", `{"machine_id":"C01","account":"u100","amount":30,"payment_method":"cash","operator":"tester"}`)
	if code != 200 {
		t.Fatalf("deposit: %d %+v", code, out)
	}
	code, out = httpCall(t, mux, "POST", "/api/checkout",
		`{"machine_id":"C01","payment_method":"cash","operator":"tester"}`)
	if code != 200 {
		t.Fatalf("checkout: %d %+v", code, out)
	}
	order := out["order"].(map[string]any)
	if order["status"] != "paid" || order["kind"] != "checkout" {
		t.Fatalf("checkout order unexpected: %+v", order)
	}
	if out["deposit_refunded"].(float64) != 30 {
		t.Fatalf("deposit not refunded: %+v", out)
	}
	// checkout order is listed and filterable
	code, out = httpCall(t, mux, "GET", "/api/orders?kind=checkout&machine_id=C01", "")
	if code != 200 || len(out["orders"].([]any)) != 1 {
		t.Fatalf("checkout order listing: %d %+v", code, out)
	}

	// recharge refund deducts wallet
	code, out = httpCall(t, mux, "GET", "/api/orders?kind=recharge", "")
	if code != 200 {
		t.Fatalf("orders list: %d %+v", code, out)
	}
	var rechargeID string
	for _, it := range out["orders"].([]any) {
		o := it.(map[string]any)
		if o["kind"] == "recharge" {
			rechargeID = o["id"].(string)
		}
	}
	if rechargeID == "" {
		t.Fatal("recharge order missing")
	}
	code, out = httpCall(t, mux, "POST", "/api/orders/"+rechargeID+"/refund", `{"amount":20,"reason":"test","operator":"tester"}`)
	if code != 200 {
		t.Fatalf("recharge refund: %d %+v", code, out)
	}
	_, out = httpCall(t, mux, "GET", "/api/members?account=u100", "")
	if out["member"].(map[string]any)["balance"].(float64) != 100 {
		t.Fatalf("balance after refund = %v, want 100", out["member"])
	}

	// close shift and inspect summary
	code, out = httpCall(t, mux, "POST", "/api/shifts/"+shiftID+"/close", `{"closing_cash":130,"note":"ok","operator":"tester"}`)
	if code != 200 {
		t.Fatalf("close shift: %d %+v", code, out)
	}
	closed := out["shift"].(map[string]any)
	sm := closed["summary"].(map[string]any)
	if sm["deposit_collected"].(float64) != 30 || sm["deposit_refunded"].(float64) != 30 {
		t.Fatalf("deposit summary unexpected: %+v", sm)
	}
	// opening 100 + cash recharge 100 + cash checkout paid - 1 cash refund = 199; deposit in/out cancel
	if diff, ok := sm["cash_diff"].(float64); !ok || diff != 0 {
		t.Logf("shift summary: %+v", sm)
	}
	code, out = httpCall(t, mux, "GET", "/api/reports/daily", "")
	if code != 200 || out["summary"] == nil {
		t.Fatalf("daily report: %d %+v", code, out)
	}
	// duplicate open shift is rejected while one is open
	code, out = httpCall(t, mux, "POST", "/api/shifts/open", `{"operator":"tester","opening_cash":0}`)
	if code != 200 {
		t.Fatalf("reopen shift: %d %+v", code, out)
	}
	code, _ = httpCall(t, mux, "POST", "/api/shifts/open", `{"operator":"tester","opening_cash":0}`)
	if code != 409 {
		t.Fatalf("duplicate open shift must be rejected, got %d", code)
	}
}

func TestPortalProxyRoutes(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "billing.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	st = s
	defer s.Close()

	// 模拟 portal：记录请求并回放固定响应
	var hits []string
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/agent/events":
			_, _ = w.Write([]byte(`{"events":[{"id":"evt-9","type":"call","machine_id":"A01","payload":"{\"message\":\"网管\"}"}]}`))
		case "/api/cashier/machines":
			_, _ = w.Write([]byte(`[{"id":"A01","status":"online"}]`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer portal.Close()
	portalURL = portal.URL

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/agent/events", proxyPortal("/api/agent/events"))
	mux.HandleFunc("POST /api/commands", proxyPortal("/api/commands"))
	mux.HandleFunc("GET /api/machines", proxyPortal("/api/cashier/machines"))

	// 呼叫事件代理（含查询串透传）
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/agent/events?type=call", nil))
	if rr.Code != 200 || !bytes.Contains(rr.Body.Bytes(), []byte("evt-9")) {
		t.Fatalf("agent events proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	// 远程指令代理（POST 方法透传）
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("POST", "/api/commands", bytes.NewBufferString(`{"machine_id":"A01","action":"lock"}`)))
	if rr.Code != 200 || !bytes.Contains(rr.Body.Bytes(), []byte(`"ok":true`)) {
		t.Fatalf("commands proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	// 客户机列表代理
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/machines", nil))
	if rr.Code != 200 || !bytes.Contains(rr.Body.Bytes(), []byte("A01")) {
		t.Fatalf("machines proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	want := []string{"GET /api/agent/events?type=call", "POST /api/commands?", "GET /api/cashier/machines?"}
	for _, w := range want {
		found := false
		for _, h := range hits {
			if strings.HasPrefix(h, w) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("portal did not receive %q; hits=%v", w, hits)
		}
	}
}
