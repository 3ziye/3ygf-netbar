// cashierui is the front-desk console service: card issuance, top-ups, check-in/out,
// machine switch, product sales and real-name verification. It only talks to
// portald over HTTP/JSON; it never connects to a database other than its own
// operation log and never keeps customer ID numbers on disk.
package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	cashierver "y-client-cashier"
	"y-client-cashier/internal/store"
	"netbar-common/config"
	"netbar-common/httpclient"
	"netbar-common/httpx"
)

//go:embed web
var webFiles embed.FS

var (
	st           *store.Store
	portalURL    string
	sharedSecret string
	client       = httpclient.NoProxy(5 * time.Second)
	verifier     = newVerificationStore(10 * time.Minute)
	appVersion   = cashierver.Version // shown on /health and the web about panel
)

type verifiedSession struct {
	Account  string
	Machine  string
	RealName string
	Expires  time.Time
}

type verificationStore struct {
	mu    sync.Mutex
	ttl   time.Duration
	items map[string]verifiedSession
}

func newVerificationStore(ttl time.Duration) *verificationStore {
	return &verificationStore{ttl: ttl, items: map[string]verifiedSession{}}
}

func (v *verificationStore) save(account, machine, realName string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	v.mu.Lock()
	defer v.mu.Unlock()
	for k, item := range v.items {
		if time.Now().After(item.Expires) {
			delete(v.items, k)
		}
	}
	v.items[token] = verifiedSession{Account: account, Machine: machine, RealName: realName,
		Expires: time.Now().Add(v.ttl)}
	return token
}

// consume uses a verification token once, so a card cannot be issued twice from
// a single identity check.
func (v *verificationStore) consume(token, account string) (verifiedSession, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	item, ok := v.items[token]
	if !ok || time.Now().After(item.Expires) || item.Account != account {
		return verifiedSession{}, false
	}
	delete(v.items, token)
	return item, true
}

type cashierConfig struct {
	Addr   string `json:"addr"`
	Portal string `json:"portal"`
	Secret string `json:"secret"`
	DB     string `json:"db"`
	DSN    string `json:"dsn"`
}

func main() {
	cfg := cashierConfig{Addr: ":19300", Portal: "http://127.0.0.1:19001", DB: "data/cashierui.db"}
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 cashierui.json）")
	flag.Parse()
	if err := config.Load(*configPath, "cashierui.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	portalURL = strings.TrimRight(cfg.Portal, "/")
	sharedSecret = cfg.Secret
	var err error
	st, err = store.Open(cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开收银端日志库失败: %v", err)
	}
	defer st.Close()
	log.Printf("cashierui %s 已启动 %s，portal=%s，存储=%s", appVersion, cfg.Addr, portalURL, st.Mode())
	log.Fatal(http.ListenAndServe(cfg.Addr, newMux()))
}

// newMux is exported to tests through the package's internal test package.
func newMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{
			"ok": true, "module": "cashierui", "version": appVersion, "portal": portalURL, "store": st.Mode(),
		})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		data, err := webFiles.ReadFile("web/index.html")
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		data, err := webFiles.ReadFile("web/icons/favicon.ico")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /icons/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		data, err := webFiles.ReadFile("web/icons/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(name, ".png") {
			w.Header().Set("Content-Type", "image/png")
		} else if strings.HasSuffix(name, ".ico") {
			w.Header().Set("Content-Type", "image/x-icon")
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /api/verify", handleVerify)
	mux.HandleFunc("POST /api/cards", handleCard)
	mux.HandleFunc("POST /api/recharge", handleRecharge)
	mux.HandleFunc("POST /api/checkin", handleCheckin)
	mux.HandleFunc("POST /api/checkout", handleCheckout)
	mux.HandleFunc("POST /api/switch", handleSwitch)
	mux.HandleFunc("GET /api/state", handleState)
	// Counter features mirroring the client UI: incoming call-staff requests,
	// remote lock/unlock (the client's idle lock) and per-seat billing lookup.
	mux.HandleFunc("GET /api/calls", handleCalls)
	mux.HandleFunc("POST /api/remote-command", handleRemoteCommand)
	mux.HandleFunc("GET /api/member", handleMemberQuery)
	mux.HandleFunc("GET /api/billing", handleBillingQuery)
	// P1 front-desk features: orders, refund/settle, member ledger, deposits, shifts, daily report.
	mux.HandleFunc("GET /api/orders", handleOrders)
	mux.HandleFunc("POST /api/orders/{id}/refund", handleOrderRefund)
	mux.HandleFunc("POST /api/orders/{id}/settle", handleOrderSettle)
	mux.HandleFunc("GET /api/member/ledger", handleMemberLedger)
	mux.HandleFunc("POST /api/deposits", handleCreateDeposit)
	mux.HandleFunc("GET /api/deposits", handleDeposits)
	mux.HandleFunc("POST /api/deposits/{id}/refund", handleRefundDeposit)
	mux.HandleFunc("GET /api/shifts/current", handleCurrentShift)
	mux.HandleFunc("POST /api/shifts/open", handleOpenShift)
	mux.HandleFunc("POST /api/shifts/{id}/close", handleCloseShift)
	mux.HandleFunc("GET /api/shifts", handleShifts)
	mux.HandleFunc("GET /api/reports/daily", handleDailyReport)
	mux.HandleFunc("POST /api/calls/{id}/ack", handleCallAck)
	mux.HandleFunc("GET /api/operations", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Operations()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"operations": list})
	})
	return mux
}

// callPortal forwards a JSON request to portald and returns the raw response.
func callPortal(method, path string, body any, query url.Values) ([]byte, int, error) {
	u := portalURL + path
	if len(query) > 0 {
		if strings.Contains(u, "?") {
			u += "&" + query.Encode()
		} else {
			u += "?" + query.Encode()
		}
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, u, reader)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if sharedSecret != "" {
		req.Header.Set("X-Cashier-Token", sharedSecret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return data, resp.StatusCode, err
}

// callJSON calls portald and decodes a JSON object.
func callJSON(method, path string, body any, query url.Values) (map[string]any, int, error) {
	data, status, err := callPortal(method, path, body, query)
	if err != nil {
		return nil, status, err
	}
	out := map[string]any{}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return out, status, nil
}

// handleVerify sends identity data to auditd through portald. Only a short-lived
// verification token is kept locally; the ID number itself is never stored here.
func handleVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID string `json:"machine_id"`
		Account   string `json:"account"`
		RealName  string `json:"real_name"`
		IDNumber  string `json:"id_number"`
		Verified  *bool  `json:"verified"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Account == "" || req.IDNumber == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id / account / id_number 必填"})
		return
	}
	if req.Verified != nil && !*req.Verified {
		httpx.WriteJSON(w, 403, map[string]any{"error": "实名核验未通过，禁止开卡或上机"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/identity", map[string]any{
		"machine_id": req.MachineID, "account": req.Account,
		"real_name": req.RealName, "id_number": req.IDNumber, "verified": true,
	}, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("实名核验上报失败: status=%d err=%v", status, err)})
		return
	}
	token := verifier.save(req.Account, req.MachineID, req.RealName)
	_ = st.Log(operator(r), "verify", req.Account, "ok", req.MachineID)
	httpx.WriteJSON(w, 200, map[string]any{
		"ok": true, "verification_token": token, "id_masked": maskID(req.IDNumber), "audit": out["log"],
	})
}

func maskID(id string) string {
	rs := []rune(id)
	if len(rs) <= 6 {
		return "***"
	}
	return string(rs[:4]) + "**********" + string(rs[len(rs)-2:])
}

func operator(r *http.Request) string {
	op := r.Header.Get("X-Operator")
	if op == "" {
		op = "cashier"
	}
	return op
}

// handleCard issues a member card after a successful real-name check.
func handleCard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account  string  `json:"account"`
		Name     string  `json:"name"`
		Level    string  `json:"level"`
		Balance  float64 `json:"initial_balance"`
		Token    string  `json:"verification_token"`
		Operator string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
		return
	}
	v, ok := verifier.consume(req.Token, req.Account)
	if !ok {
		httpx.WriteJSON(w, 403, map[string]any{"error": "请先完成实名核验（或核验已过期）"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/member", map[string]any{
		"account": req.Account, "name": req.Name, "level": req.Level, "balance": 0,
	}, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("开卡失败: status=%d err=%v", status, err)})
		return
	}
	renewal := map[string]any(nil)
	if req.Balance > 0 {
		renewal, status, err = callJSON("POST", "/api/cashier/recharge?account="+url.PathEscape(req.Account), map[string]any{
			"amount": req.Balance, "memo": "开卡预存",
		}, nil)
		if err != nil || status != 200 {
			log.Printf("开卡后预存失败: status=%d err=%v", status, err)
		}
	}
	op := req.Operator
	if op == "" {
		op = "cashier"
	}
	_ = st.Log(op, "card", req.Account, "ok", v.Machine)
	httpx.WriteJSON(w, 200, map[string]any{
		"ok": true, "member": out["member"], "recharge": renewal, "verified_by": v.RealName,
	})
}

func handleCheckin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID     string  `json:"machine_id"`
		Account       string  `json:"account"`
		RoomType      string  `json:"room_type"`
		Balance       float64 `json:"balance"`
		Deposit       float64 `json:"deposit"`
		PaymentMethod string  `json:"payment_method"`
		Memo          string  `json:"memo"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	body := map[string]any{"machine_id": req.MachineID}
	if req.Account != "" {
		body["account"] = req.Account
	}
	if req.RoomType != "" {
		body["room_type"] = req.RoomType
	}
	if req.Balance > 0 {
		body["balance"] = req.Balance
	}
	// The member tier is a billing-rate input; read it through portald so the
	// cashier never queries shopd directly.
	if req.Account != "" {
		if m, code, err := callJSON("GET", "/api/member", nil, url.Values{"account": {req.Account}}); err == nil && code == 200 {
			if level, _ := m["member"].(map[string]any)["level"].(string); level != "" {
				body["member_level"] = level
			}
		}
	}
	out, status, err := callJSON("POST", "/api/cashier/checkin", body, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("上机失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	// Optional deposit collected at check-in.
	if req.Deposit > 0 {
		pm := req.PaymentMethod
		if pm == "" {
			pm = "cash"
		}
		dep, dstatus, derr := callJSON("POST", "/api/cashier/deposits", map[string]any{
			"machine_id": req.MachineID, "account": req.Account, "amount": req.Deposit,
			"payment_method": pm, "memo": req.Memo, "operator": req.Operator,
		}, nil)
		if derr != nil || dstatus != 200 {
			out["deposit_error"] = fmt.Sprintf("押金收取失败: status=%d err=%v %v", dstatus, derr, dep["error"])
		} else {
			out["deposit"] = dep["deposit"]
		}
	}
	_ = st.Log(req.Operator, "checkin", req.MachineID, "ok", req.Account)
	httpx.WriteJSON(w, 200, out)
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID     string  `json:"machine_id"`
		PaymentMethod string  `json:"payment_method"`
		Discount      float64 `json:"discount"`
		Credit        float64 `json:"credit"`
		Memo          string  `json:"memo"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	body := map[string]any{"machine_id": req.MachineID, "operator": req.Operator,
		"payment_method": req.PaymentMethod, "discount": req.Discount, "credit": req.Credit, "memo": req.Memo}
	out, status, err := callJSON("POST", "/api/cashier/checkout", body, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("下机失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "checkout", req.MachineID, "ok", req.PaymentMethod)
	httpx.WriteJSON(w, 200, out)
}

func handleSwitch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID    string `json:"session_id"`
		NewMachineID string `json:"new_machine_id"`
		Operator     string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SessionID == "" || req.NewMachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "session_id / new_machine_id 必填"})
		return
	}
	q := url.Values{"session_id": {req.SessionID}}
	out, status, err := callJSON("POST", "/api/cashier/switch", map[string]any{"new_machine_id": req.NewMachineID}, q)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("换机失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "switch", req.SessionID, "ok", req.NewMachineID)
	httpx.WriteJSON(w, 200, out)
}

func handleRecharge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account       string  `json:"account"`
		Amount        float64 `json:"amount"`
		Bonus         float64 `json:"bonus"`
		Memo          string  `json:"memo"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" || req.Amount <= 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 与 amount 必填"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/recharge", map[string]any{
		"amount": req.Amount, "bonus": req.Bonus, "memo": req.Memo,
		"payment_method": req.PaymentMethod, "operator": req.Operator,
	}, url.Values{"account": {req.Account}})
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("充值失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "recharge", req.Account, "ok", fmt.Sprintf("%.2f", req.Amount))
	httpx.WriteJSON(w, 200, out)
}

// handleState aggregates the front-desk view from portald; unavailable modules
// degrade to empty lists instead of blocking the console.
func handleMemberQuery(w http.ResponseWriter, r *http.Request) {
	account := r.URL.Query().Get("account")
	if account == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
		return
	}
	out, status, err := callJSON("GET", "/api/member", nil, url.Values{"account": {account}})
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "会员查询失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

func handleState(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machine_id")
	account := r.URL.Query().Get("account")
	state := map[string]any{"machines": []any{}, "sessions": []any{},
		"member": nil, "identity_logs": []any{}, "operations": []any{}}
	for key, spec := range map[string]struct {
		path  string
		query url.Values
	}{
		"machines":      {"/api/cashier/machines", nil},
		"sessions":      {"/api/cashier/sessions", nil},
		"identity_logs": {"/api/cashier/identity-logs", url.Values{"machine_id": {machineID}}},
	} {
		data, status, err := callPortal("GET", spec.path, nil, spec.query)
		if err != nil || status != 200 {
			continue
		}
		var decoded any
		if json.Unmarshal(data, &decoded) == nil {
			state[key] = decoded
		}
	}
	if account != "" {
		if m, status, err := callJSON("GET", "/api/member", nil, url.Values{"account": {account}}); err == nil && status == 200 {
			state["member"] = m["member"]
		}
	}
	if ops, err := st.Operations(); err == nil {
		state["operations"] = ops
	}
	httpx.WriteJSON(w, 200, state)
}

// handleCalls returns recent customer call-staff requests reported by client
// machines (portal persists them as type=call events); newest first, capped.
func handleCalls(w http.ResponseWriter, r *http.Request) {
	data, status, err := callPortal("GET", "/api/agent/events", nil, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("读取呼叫事件失败: status=%d err=%v", status, err)})
		return
	}
	var decoded struct {
		Events []struct {
			ID        string          `json:"id"`
			MachineID string          `json:"machine_id"`
			Type      string          `json:"type"`
			Payload   json.RawMessage `json:"payload"`
			CreatedAt string          `json:"created_at"`
		} `json:"events"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "解析呼叫事件失败: " + err.Error()})
		return
	}
	acks, _ := st.CallAcks()
	calls := []map[string]any{}
	for _, e := range decoded.Events {
		if e.Type != "call" {
			continue
		}
		// Portal may store the payload as a JSON object (MySQL JSON column) or a
		// JSON-encoded string depending on the storage backend; accept both.
		var obj map[string]any
		if err := json.Unmarshal(e.Payload, &obj); err != nil {
			var s string
			if json.Unmarshal(e.Payload, &s) == nil {
				_ = json.Unmarshal([]byte(s), &obj)
			}
		}
		msg := ""
		if obj != nil {
			msg, _ = obj["message"].(string)
		}
		status, ackOp, ackAt := "pending", "", ""
		if a, ok := acks[e.ID]; ok {
			status, _ = a["status"].(string)
			ackOp, _ = a["operator"].(string)
			ackAt, _ = a["updated_at"].(string)
		}
		calls = append(calls, map[string]any{
			"id": e.ID, "machine_id": e.MachineID,
			"message": msg, "created_at": e.CreatedAt,
			"status": status, "operator": ackOp, "acked_at": ackAt,
		})
		if len(calls) >= 50 {
			break
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"calls": calls, "total": len(calls)})
}

// handleRemoteCommand queues a lock/unlock command for a seat through portald;
// the client daemon pulls it and performs the action (same path as billing alerts).
func handleRemoteCommand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID string `json:"machine_id"`
		Action    string `json:"action"`
		Reason    string `json:"reason"`
		Operator  string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	action := req.Action
	if action != "lock" && action != "unlock" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "action 仅支持 lock / unlock"})
		return
	}
	body := map[string]any{"machine_id": req.MachineID, "action": action}
	if req.Reason != "" {
		body["payload"] = map[string]any{"message": req.Reason}
	}
	out, status, err := callJSON("POST", "/api/commands", body, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("下发指令失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "remote_"+action, req.MachineID, "ok", req.Reason)
	httpx.WriteJSON(w, 200, out)
}

// handleBillingQuery proxies the per-seat live billing session (balance,
// remaining seconds, account), mirroring the client's billing dialog.
func handleBillingQuery(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machine_id")
	if machineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	out, status, err := callJSON("GET", "/api/billing/session", nil, url.Values{"machine_id": {machineID}})
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "计费查询失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

// ---------------------------------------------------------------- P1 handlers

func handleCallAck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status   string `json:"status"`
		Operator string `json:"operator"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	if req.Status == "" {
		req.Status = "handled"
	}
	if req.Status != "handled" && req.Status != "pending" && req.Status != "cancelled" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "status 仅支持 handled / pending / cancelled"})
		return
	}
	id := r.PathValue("id")
	if err := st.AckCall(id, req.Status, req.Operator); err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	_ = st.Log(req.Operator, "call_"+req.Status, id, "ok", "")
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "id": id, "status": req.Status, "operator": req.Operator})
}

func handleOrders(w http.ResponseWriter, r *http.Request) {
	q := url.Values{}
	for _, k := range []string{"kind", "status", "account", "machine_id", "shift_id", "date"} {
		if v := r.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	out, status, err := callJSON("GET", "/api/cashier/orders", nil, q)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "读取订单失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

func handleOrderRefund(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount        float64 `json:"amount"`
		Reason        string  `json:"reason"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求体无效"})
		return
	}
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	id := r.PathValue("id")
	out, status, err := callJSON("POST", "/api/cashier/orders/"+url.PathEscape(id)+"/refund", map[string]any{
		"amount": req.Amount, "reason": req.Reason, "payment_method": req.PaymentMethod, "operator": req.Operator,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "退款失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "refund", id, "ok", fmt.Sprintf("%.2f %s", req.Amount, req.Reason))
	}
	httpx.WriteJSON(w, status, out)
}

func handleOrderSettle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount        float64 `json:"amount"`
		PaymentMethod string  `json:"payment_method"`
		Operator      string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求体无效"})
		return
	}
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	id := r.PathValue("id")
	out, status, err := callJSON("POST", "/api/cashier/orders/"+url.PathEscape(id)+"/settle", map[string]any{
		"amount": req.Amount, "payment_method": req.PaymentMethod, "operator": req.Operator,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "挂账收款失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "settle", id, "ok", fmt.Sprintf("%.2f %s", req.Amount, req.PaymentMethod))
	}
	httpx.WriteJSON(w, status, out)
}

func handleMemberLedger(w http.ResponseWriter, r *http.Request) {
	account := r.URL.Query().Get("account")
	if account == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 必填"})
		return
	}
	out, status, err := callJSON("GET", "/api/cashier/members/"+url.PathEscape(account)+"/ledger", nil, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "会员流水查询失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Amount <= 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 与 amount 必填"})
		return
	}
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	out, status, err := callJSON("POST", "/api/cashier/deposits", map[string]any{
		"machine_id": req.MachineID, "account": req.Account, "amount": req.Amount,
		"payment_method": req.PaymentMethod, "memo": req.Memo, "operator": req.Operator,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "押金收取失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "deposit", req.MachineID, "ok", fmt.Sprintf("%.2f %s", req.Amount, req.PaymentMethod))
	}
	httpx.WriteJSON(w, status, out)
}

func handleDeposits(w http.ResponseWriter, r *http.Request) {
	q := url.Values{}
	for _, k := range []string{"status", "machine_id"} {
		if v := r.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	out, status, err := callJSON("GET", "/api/cashier/deposits", nil, q)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "押金查询失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

func handleRefundDeposit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount   float64 `json:"amount"`
		Memo     string  `json:"memo"`
		Operator string  `json:"operator"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	id := r.PathValue("id")
	out, status, err := callJSON("POST", "/api/cashier/deposits/"+url.PathEscape(id)+"/refund", map[string]any{
		"amount": req.Amount, "memo": req.Memo, "operator": req.Operator,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "押金退还失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "deposit_refund", id, "ok", fmt.Sprintf("%.2f", req.Amount))
	}
	httpx.WriteJSON(w, status, out)
}

func handleCurrentShift(w http.ResponseWriter, r *http.Request) {
	out, status, err := callJSON("GET", "/api/cashier/shifts/current", nil, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "读取班次失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

func handleOpenShift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Operator    string  `json:"operator"`
		OpeningCash float64 `json:"opening_cash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求体无效"})
		return
	}
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	out, status, err := callJSON("POST", "/api/cashier/shifts/open", map[string]any{
		"operator": req.Operator, "opening_cash": req.OpeningCash,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "开班失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "shift_open", "", "ok", fmt.Sprintf("%.2f", req.OpeningCash))
	}
	httpx.WriteJSON(w, status, out)
}

func handleCloseShift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClosingCash float64 `json:"closing_cash"`
		Note        string  `json:"note"`
		Operator    string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求体无效"})
		return
	}
	if req.Operator == "" {
		req.Operator = operator(r)
	}
	id := r.PathValue("id")
	out, status, err := callJSON("POST", "/api/cashier/shifts/"+url.PathEscape(id)+"/close", map[string]any{
		"closing_cash": req.ClosingCash, "note": req.Note, "operator": req.Operator,
	}, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "交班失败: " + err.Error()})
		return
	}
	if status == 200 {
		_ = st.Log(req.Operator, "shift_close", id, "ok", fmt.Sprintf("%.2f", req.ClosingCash))
	}
	httpx.WriteJSON(w, status, out)
}

func handleShifts(w http.ResponseWriter, r *http.Request) {
	out, status, err := callJSON("GET", "/api/cashier/shifts", nil, nil)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "读取交班记录失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}

func handleDailyReport(w http.ResponseWriter, r *http.Request) {
	q := url.Values{}
	if d := r.URL.Query().Get("date"); d != "" {
		q.Set("date", d)
	}
	out, status, err := callJSON("GET", "/api/cashier/reports/daily", nil, q)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "日结报表失败: " + err.Error()})
		return
	}
	httpx.WriteJSON(w, status, out)
}
