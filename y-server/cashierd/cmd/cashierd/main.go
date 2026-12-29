// cashierd handles check-in/check-out, pricing, and time-based charging. SQLite (transitional) or MySQL storage, switchable via config.
// 客户端收银台（cashier）只连接本服务；本服务负责连接 portal-ui 拉取呼叫事件、
// 下发远程指令并转发客户机列表（按架构：客户端收银台 → 服务端收银台 → portal）。
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	billingver "cashierd"
	"cashierd/internal/pricing"
	"cashierd/internal/store"
	"netbar-common/config"
	"netbar-common/httpx"
)

var st *store.Store

type billingConfig struct {
	Addr   string `json:"addr"`
	DB     string `json:"db"`
	DSN    string `json:"dsn"`
	Portal string `json:"portal"`
}

var portalURL string

// portalClient 只在服务端内网与 portal-ui 之间通信，禁用系统代理。
var portalClient = &http.Client{Timeout: 5 * time.Second}

// proxyPortal 把请求原样转发给 portal-ui 并回写状态与响应体。
func proxyPortal(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := portalURL + path
		if q := r.URL.RawQuery; q != "" {
			u += "?" + q
		}
		req, err := http.NewRequest(r.Method, u, nil)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": err.Error()})
			return
		}
		resp, err := portalClient.Do(req)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "portal 不可用: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(data)
	}
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 cashierd.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg billingConfig
	if err := config.Defaults("cashierd", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("cashierd", *configPath, "cashierd.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "cashierd.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	portalURL = strings.TrimRight(cfg.Portal, "/")

	var err error
	st, err = store.Open(cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开计费数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "module": "cashierd", "version": billingver.Version, "store": st.Mode()})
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
	// P1 cashier back office: orders, refunds, credit settlement, deposits, shifts, reports, ledger.
	mux.HandleFunc("GET /api/orders", handleOrders)
	mux.HandleFunc("GET /api/orders/{id}", handleOrder)
	mux.HandleFunc("POST /api/orders/{id}/refund", handleOrderRefund)
	mux.HandleFunc("POST /api/orders/{id}/settle", handleOrderSettle)
	mux.HandleFunc("GET /api/members/{account}/ledger", handleMemberLedger)
	mux.HandleFunc("POST /api/deposits", handleCreateDeposit)
	mux.HandleFunc("GET /api/deposits", handleDeposits)
	mux.HandleFunc("POST /api/deposits/{id}/refund", handleRefundDeposit)
	mux.HandleFunc("POST /api/shifts/open", handleOpenShift)
	mux.HandleFunc("GET /api/shifts/current", handleCurrentShift)
	mux.HandleFunc("POST /api/shifts/{id}/close", handleCloseShift)
	mux.HandleFunc("GET /api/shifts", handleShifts)
	mux.HandleFunc("GET /api/reports/daily", handleDailyReport)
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
	// Member wallet and real-name verification records (member accounts and identity records are consolidated into billing; public-security identity integration is also handled here in the future).
	mux.HandleFunc("POST /api/members", handleUpsertMember)
	mux.HandleFunc("GET /api/members", handleMember)
	mux.HandleFunc("POST /api/members/{account}/recharge", handleMemberRecharge)
	mux.HandleFunc("POST /api/members/{account}/consume", handleMemberConsume)
	mux.HandleFunc("POST /api/identity", handleIdentity)
	mux.HandleFunc("GET /api/identity/logs", handleIdentityLogs)
	// 面向客户端收银台的 portal 代理：呼叫事件（portal agent events）、远程锁机指令、
	// 客户机列表（portal 聚合 clientmgrd）。客户端收银台不直连 portal，全部经由本服务。
	mux.HandleFunc("GET /api/agent/events", proxyPortal("/api/agent/events"))
	mux.HandleFunc("POST /api/commands", proxyPortal("/api/commands"))
	mux.HandleFunc("GET /api/machines", proxyPortal("/api/cashier/machines"))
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

	log.Printf("cashierd 已启动 %s，存储=%s，portal=%s", cfg.Addr, st.Mode(), portalURL)
	log.Fatal(http.ListenAndServe(cfg.Addr, mux))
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
		SessionID     string  `json:"session_id"`
		MachineID     string  `json:"machine_id"`
		PaymentMethod string  `json:"payment_method"`
		Discount      float64 `json:"discount"`
		Credit        float64 `json:"credit"`
		Memo          string  `json:"memo"`
		Operator      string  `json:"operator"`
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
	sess, order, depositRefunded, err := st.CheckoutWithOptions(req.SessionID, store.CheckoutOptions{
		PaymentMethod: req.PaymentMethod, Discount: req.Discount, Credit: req.Credit,
		Memo: req.Memo, Operator: req.Operator,
	})
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "session": sess, "order": order, "deposit_refunded": depositRefunded})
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

// handleDailyStats returns billing totals for a day (?date=YYYY-MM-DD, defaults to today), for portal-ui to report IDC operations metrics.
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

// ---------- Member wallet and real-name verification ----------

// handleUpsertMember registers a member (used for opening a card; repeated submissions only update name/tier).
func handleUpsertMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account string `json:"account"`
		Name    string `json:"name"`
		Level   string `json:"level"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
		return
	}
	m, err := st.UpsertMember(req.Account, req.Name, req.Level)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "member": m})
}

// handleMember queries a member (?account= required).
func handleMember(w http.ResponseWriter, r *http.Request) {
	account := r.URL.Query().Get("account")
	if account == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
		return
	}
	m, err := st.Member(account)
	if err != nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"member": m})
}

// handleMemberRecharge tops up a member's balance and returns the reference (which portal-ui uses to renew sessions idempotently).
func handleMemberRecharge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount        float64 `json:"amount"`
		Bonus         float64 `json:"bonus"`
		Memo          string  `json:"memo"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	m, err := st.RechargeWithOptions(r.PathValue("account"), req.Amount, req.Bonus, req.PaymentMethod, req.Memo, req.Operator)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "member": m})
}

// handleMemberConsume deducts a member's balance; 402 on insufficient balance.
func handleMemberConsume(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount float64 `json:"amount"`
		Memo   string  `json:"memo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	m, err := st.Consume(r.PathValue("account"), req.Amount, req.Memo)
	if err != nil {
		httpx.WriteJSON(w, 402, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "member": m})
}

// handleIdentity archives a real-name verification result (only the masked ID number is stored; public-security identity integration goes here).
func handleIdentity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID string `json:"machine_id"`
		Account   string `json:"account"`
		RealName  string `json:"real_name"`
		IDNumber  string `json:"id_number"`
		Verified  *bool  `json:"verified"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" || req.IDNumber == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account / id_number 必填"})
		return
	}
	verified := req.Verified == nil || *req.Verified
	if !verified {
		httpx.WriteJSON(w, 403, map[string]any{"error": "实名核验未通过，禁止开卡或上机"})
		return
	}
	log, err := st.SaveIdentity(req.MachineID, req.Account, req.RealName, maskIDNumber(req.IDNumber), verified)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "log": log})
}

// handleIdentityLogs queries real-name verification records (?machine_id= optional).
func handleIdentityLogs(w http.ResponseWriter, r *http.Request) {
	list, err := st.IdentityLogs(r.URL.Query().Get("machine_id"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"logs": list})
}

// maskIDNumber masks an ID number: keep first 4 and last 2 characters.
func maskIDNumber(id string) string {
	rs := []rune(id)
	if len(rs) <= 6 {
		return "***"
	}
	return string(rs[:4]) + "**********" + string(rs[len(rs)-2:])
}

// ---------- P1 cashier back office handlers ----------

func handleOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := st.Orders(q.Get("kind"), q.Get("status"), q.Get("account"), q.Get("machine_id"), q.Get("shift_id"), q.Get("date"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"orders": list, "count": len(list)})
}

func handleOrder(w http.ResponseWriter, r *http.Request) {
	o, err := st.Order(r.PathValue("id"))
	if err != nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"order": o})
}

func handleOrderRefund(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount        float64 `json:"amount"`
		Reason        string  `json:"reason"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	out, err := st.RefundOrder(r.PathValue("id"), req.Amount, req.Reason, req.PaymentMethod, req.Operator)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func handleOrderSettle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount        float64 `json:"amount"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	out, err := st.SettleOrder(r.PathValue("id"), req.Amount, req.PaymentMethod, req.Operator)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func handleMemberLedger(w http.ResponseWriter, r *http.Request) {
	list, err := st.MemberLedger(r.PathValue("account"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ledger": list, "count": len(list)})
}

func handleCreateDeposit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID     string  `json:"machine_id"`
		Account       string  `json:"account"`
		Amount        float64 `json:"amount"`
		PaymentMethod string  `json:"payment_method"`
		Memo          string  `json:"memo"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	d, err := st.CreateDeposit(req.MachineID, req.Account, req.Amount, req.PaymentMethod, req.Memo, req.Operator)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "deposit": d})
}

func handleDeposits(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := st.Deposits(q.Get("status"), q.Get("machine_id"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"deposits": list, "count": len(list)})
}

func handleRefundDeposit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount   float64 `json:"amount"`
		Operator string  `json:"operator"`
		Memo     string  `json:"memo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	out, err := st.RefundDeposit(r.PathValue("id"), req.Amount, req.Operator, req.Memo)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func handleOpenShift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Operator    string  `json:"operator"`
		OpeningCash float64 `json:"opening_cash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	sh, err := st.OpenShift(req.Operator, req.OpeningCash)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "shift": sh})
}

func handleCurrentShift(w http.ResponseWriter, r *http.Request) {
	sh, err := st.CurrentShift()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"shift": sh})
}

func handleCloseShift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClosingCash float64 `json:"closing_cash"`
		Note        string  `json:"note"`
		Operator    string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	out, err := st.CloseShift(r.PathValue("id"), req.ClosingCash, req.Note, req.Operator)
	if err != nil {
		httpx.WriteJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func handleShifts(w http.ResponseWriter, r *http.Request) {
	list, err := st.Shifts()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"shifts": list, "count": len(list)})
}

func handleDailyReport(w http.ResponseWriter, r *http.Request) {
	out, err := st.DailyReport(r.URL.Query().Get("date"))
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, out)
}
