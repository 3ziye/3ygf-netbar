package backend

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"netbar-common/httpx"
	"portal-ui/internal/auth"
	"portal-ui/internal/idcreport"
	"portal-ui/internal/portal"
	"portal-ui/internal/store"
)

func newTestMobile(t *testing.T) (*mobileService, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir+"/mobile.db", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	am := auth.New(st, "store-001", "strict")
	p, err := portal.New("http://127.0.0.1:1", dir)
	if err != nil {
		t.Fatal(err)
	}
	rep := idcreport.New("http://127.0.0.1:1", "store-001", "test", "v0", "", "")
	cashier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/members":
			_, _ = w.Write([]byte(`{"ok":true,"member":{"account":"alice","balance":12.5,"level":"gold"}}`))
		case "/api/sessions":
			_, _ = w.Write([]byte(`{"ok":true,"count":1,"sessions":[{"machine_id":"A01","account":"alice"}]}`))
		default:
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	t.Cleanup(cashier.Close)
	cfg := func() portalConfig { return portalConfig{Cashier: cashier.URL, Clientmgr: "http://127.0.0.1:2"} }
	m := newMobileService(st, am, p, &forwarder{st: st, broker: httpx.NewSSEBroker(8)}, rep, cfg)
	return m, st
}

func mobileGrant(t *testing.T, st *store.Store, userID, role, account string) {
	t.Helper()
	if err := st.UpsertGrant(store.Grant{UserID: userID, StoreID: "store-001", Role: role, Account: account}); err != nil {
		t.Fatal(err)
	}
}

func TestMobileRoleGate(t *testing.T) {
	m, _ := newTestMobile(t)
	mobileGrant(t, m.st, "u_cust", "customer", "alice")
	mobileGrant(t, m.st, "u_mgr", "manager", "alice")

	// 顾客能查自己，但不能看门店内容或下发控制。
	for _, payload := range []map[string]any{
		{"action": "member.balance", "user_id": "u_cust"},
		{"action": "session.status", "user_id": "u_cust"},
	} {
		resp, err := m.Handle(payload)
		if err != nil {
			t.Fatalf("%v: %v", payload, err)
		}
		if resp.(map[string]any)["ok"] != true {
			t.Fatalf("customer read own data must pass: %v -> %v", payload, resp)
		}
	}
	for _, action := range []string{"store.overview", "machines.list", "command.lock"} {
		resp, _ := m.Handle(map[string]any{"action": action, "user_id": "u_cust", "confirm": true})
		if resp.(map[string]any)["ok"] != false {
			t.Fatalf("customer must be denied for %s: %v", action, resp)
		}
	}

	// 缺 confirm 的控制动作必须拒绝。
	resp, _ := m.Handle(map[string]any{"action": "command.lock", "user_id": "u_mgr", "params": map[string]any{"machine_id": "A01"}})
	if resp.(map[string]any)["ok"] != false {
		t.Fatalf("control without confirm must fail: %v", resp)
	}
}

func TestMobileControlAndStatus(t *testing.T) {
	m, _ := newTestMobile(t)
	mobileGrant(t, m.st, "u_mgr", "manager", "alice")

	resp, _ := m.Handle(map[string]any{
		"action": "command.lock", "user_id": "u_mgr", "request_id": "req-lock-1", "confirm": true,
		"params": map[string]any{"machine_id": "A01"},
	})
	out := resp.(map[string]any)
	if out["ok"] != true {
		t.Fatalf("lock command failed: %v", out)
	}
	cmdID := out["command_id"].(string)

	// 同 request_id 重放必须命中幂等缓存。
	resp2, _ := m.Handle(map[string]any{
		"action": "command.lock", "user_id": "u_mgr", "request_id": "req-lock-1", "confirm": true,
		"params": map[string]any{"machine_id": "A01"},
	})
	out2 := resp2.(map[string]any)
	if out2["idempotent"] != true {
		t.Fatalf("replay must be idempotent: %v", out2)
	}
	if out2["command_id"] != cmdID {
		t.Fatalf("idempotent replay returned different command: %v vs %v", out2["command_id"], cmdID)
	}

	// command.status 可查执行结果。
	resp3, _ := m.Handle(map[string]any{
		"action": "command.status", "user_id": "u_mgr",
		"params": map[string]any{"command_id": cmdID},
	})
	out3 := resp3.(map[string]any)
	if out3["ok"] != true {
		t.Fatalf("command.status failed: %v", out3)
	}
	// 不存在的指令必须报错。
	resp4, _ := m.Handle(map[string]any{
		"action": "command.status", "user_id": "u_mgr",
		"params": map[string]any{"command_id": "cmd-nope"},
	})
	if resp4.(map[string]any)["ok"] != false {
		t.Fatalf("unknown command must fail: %v", resp4)
	}
}

func TestMobileMemberBalanceAndSession(t *testing.T) {
	m, _ := newTestMobile(t)
	mobileGrant(t, m.st, "u_cust", "customer", "alice")

	resp, _ := m.Handle(map[string]any{"action": "member.balance", "user_id": "u_cust"})
	out := resp.(map[string]any)
	if out["ok"] != true || out["balance"] != 12.5 {
		t.Fatalf("balance query: %v", out)
	}

	resp2, _ := m.Handle(map[string]any{"action": "session.status", "user_id": "u_cust"})
	out2 := resp2.(map[string]any)
	if out2["ok"] != true || out2["active"] != true {
		t.Fatalf("session status: %v", out2)
	}

	// 未绑定账号的顾客余额查询必须报错。
	mobileGrant(t, m.st, "u_none", "customer", "")
	resp3, _ := m.Handle(map[string]any{"action": "member.balance", "user_id": "u_none"})
	if resp3.(map[string]any)["ok"] != false {
		t.Fatalf("no-account balance must fail: %v", resp3)
	}
}

func TestMobileAuditWritten(t *testing.T) {
	m, _ := newTestMobile(t)
	mobileGrant(t, m.st, "u_mgr", "manager", "alice")
	_, _ = m.Handle(map[string]any{
		"action": "command.broadcast", "user_id": "u_mgr", "confirm": true,
		"params": map[string]any{"machine_id": "A01", "message": "五分钟后关店"},
	})
	rows, err := m.st.DB().Query(`SELECT action FROM auth_audit ORDER BY at DESC LIMIT 20`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatal(err)
		}
		if action == "mobile.command.broadcast" {
			found = true
		}
	}
	if !found {
		t.Fatal("mobile control action must be audited")
	}
}
