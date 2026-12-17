// billingd handles check-in/check-out, pricing, and time-based charging. SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"netbar-billing/internal/pricing"
	"netbar-billing/internal/store"
	"netbar-common/config"
	"netbar-common/httpx"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9101", "监听地址")
	dbPath := flag.String("db", "data/billingd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 billingd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	config.Load(*configPath, "billingd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开计费数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "module": "billingd", "store": st.Mode()})
	})
	mux.HandleFunc("POST /api/checkin", handleCheckin)
	mux.HandleFunc("GET /api/session", handleSession)
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.ActiveSessions()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"sessions": list, "count": len(list)})
	})
	mux.HandleFunc("POST /api/checkout", handleCheckout)
	mux.HandleFunc("POST /api/sessions/{id}/switch", handleSwitch)
	mux.HandleFunc("POST /api/session/renew", handleRenew)
	mux.HandleFunc("GET /api/transactions", handleTransactions)
	mux.HandleFunc("GET /api/rules", handleRules)
	mux.HandleFunc("POST /api/rules", handleUpsertRule)
	mux.HandleFunc("GET /api/pricing-rules", handlePricingRules)
	mux.HandleFunc("POST /api/pricing-rules", handleUpsertPricingRule)
	mux.HandleFunc("DELETE /api/pricing-rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := st.DeletePricingRule(r.PathValue("id")); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// Billing details (persisted per minute) and alerts (low balance / low time).
	mux.HandleFunc("GET /api/stats/daily", handleDailyStats)
	mux.HandleFunc("GET /api/details", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Details(r.URL.Query().Get("session_id"), r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"details": list})
	})
	mux.HandleFunc("GET /api/alerts", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Alerts(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"alerts": list})
	})
	// Manually trigger one billing tick (useful for testing and backfilling).
	mux.HandleFunc("POST /api/tick", func(w http.ResponseWriter, r *http.Request) {
		details, alerts, err := st.Tick()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "details": details, "alerts": alerts})
	})

	// Background billing tick: writes details and generates alerts every minute.
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for range t.C {
			if d, a, err := st.Tick(); err == nil && (d > 0 || a > 0) {
				log.Printf("计费心跳：明细 %d 条，预警 %d 条", d, a)
			}
		}
	}()

	log.Printf("billingd 已启动 %s，存储=%s", *addr, st.Mode())
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func handleCheckin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID   string  `json:"machine_id"`
		Account     string  `json:"account"`
		Balance     float64 `json:"balance"`
		MemberLevel string  `json:"member_level"`
		RoomType    string  `json:"room_type"`
		At          string  `json:"at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	if req.Account == "" {
		req.Account = "guest"
	}
	if req.Balance <= 0 {
		req.Balance = 28.5 // demo balance; production queries the member balance from shopd.
	}
	at := time.Now()
	if req.At != "" {
		if t, err := time.Parse(time.RFC3339, req.At); err == nil {
			at = t
		}
	}
	sess, err := st.CheckinWithOptions(req.MachineID, req.Account, req.Balance, pricing.Input{
		MemberLevel: req.MemberLevel, RoomType: req.RoomType, At: at,
	})
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "session": sess})
}

func handleSession(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machine_id")
	if machineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	sess, err := st.ActiveSession(machineID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	if sess == nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": "机位 " + machineID + " 无进行中的会话"})
		return
	}
	httpx.WriteJSON(w, 200, sess)
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
		MachineID string `json:"machine_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	if req.SessionID == "" && req.MachineID != "" {
		sess, err := st.ActiveSession(req.MachineID)
		if err == nil && sess != nil {
			req.SessionID = sess.ID
		}
	}
	if req.SessionID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "session_id 或 machine_id 必填"})
		return
	}
	sess, err := st.Checkout(req.SessionID)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "session": sess})
}

// handleSwitch moves an active session to another seat (cashier machine-switch flow).
func handleSwitch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NewMachineID string `json:"new_machine_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.NewMachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "new_machine_id 必填"})
		return
	}
	sess, err := st.Switch(r.PathValue("id"), req.NewMachineID)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "session": sess})
}

// handleRenew extends active sessions after a member top-up. Reference is the
// shop member transaction ID and makes repeated notifications idempotent.
func handleRenew(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account   string  `json:"account"`
		Amount    float64 `json:"amount"`
		Reference string  `json:"reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	out, err := st.Renew(req.Account, req.Amount, req.Reference)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func handleTransactions(w http.ResponseWriter, r *http.Request) {
	list, err := st.ListTransactions(r.URL.Query().Get("machine_id"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"transactions": list})
}

func handleRules(w http.ResponseWriter, r *http.Request) {
	rules, err := st.PricingRules()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"rules":         []map[string]any{{"id": "rule-standard", "name": "标准时段", "hourly_price": 5.0, "active": 1}},
		"pricing_rules": rules,
	})
}

func handlePricingRules(w http.ResponseWriter, r *http.Request) {
	rules, err := st.PricingRules()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"rules": rules})
}

func handleUpsertPricingRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		Scope       string  `json:"scope"`
		Match       string  `json:"match"`
		HourlyPrice float64 `json:"hourly_price"`
		DailyCap    float64 `json:"daily_cap"`
		Priority    int     `json:"priority"`
		Active      *bool   `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	if req.ID == "" || req.Name == "" || req.HourlyPrice <= 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "id/name/hourly_price 必填"})
		return
	}
	if req.Scope != "time" && req.Scope != "member" && req.Scope != "room" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "scope 必须是 time/member/room"})
		return
	}
	if req.Scope == "time" && !validWindow(req.Match) {
		httpx.WriteJSON(w, 400, map[string]any{"error": "match 必须是 HH:MM-HH:MM"})
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	rule := pricing.Rule{ID: req.ID, Name: req.Name, Scope: req.Scope, Match: req.Match,
		HourlyPrice: req.HourlyPrice, DailyCap: req.DailyCap, Priority: req.Priority, Active: active}
	if err := st.UpsertPricingRule(rule); err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// validWindow is the HTTP-layer guard; pricing.Select ignores malformed rules as a fallback.
func validWindow(s string) bool {
	parts := strings.Split(s, "-")
	return len(parts) == 2 && len(parts[0]) == 5 && len(parts[1]) == 5 &&
		parts[0][2] == ':' && parts[1][2] == ':'
}

func handleUpsertRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		HourlyPrice float64 `json:"hourly_price"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Name == "" || req.HourlyPrice <= 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "id/name/hourly_price 必填"})
		return
	}
	if err := st.UpsertRule(req.ID, req.Name, req.HourlyPrice); err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// handleDailyStats returns billing totals for a day (?date=YYYY-MM-DD, defaults to today), for portald to report IDC operations metrics.
func handleDailyStats(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	out, err := st.DailyStats(date)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}
