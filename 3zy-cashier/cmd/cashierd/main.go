// cashierd is the front-desk console service: card issuance, top-ups, check-in/out,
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

	"netbar-cashier/internal/store"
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

func main() {
	addr := flag.String("addr", ":19300", "监听地址")
	portal := flag.String("portal", "http://127.0.0.1:19001", "portald 地址")
	secret := flag.String("secret", "", "与 portald -cashier-secret 一致的共享密钥")
	dbPath := flag.String("db", "data/cashierd.db", "SQLite 操作日志路径")
	dsn := flag.String("dsn", "", "MySQL DSN（非空时优先）")
	configPath := flag.String("config", "", "JSON 配置文件（默认同目录 cashierd.json）")
	flag.Parse()
	config.Load(*configPath, "cashierd.json")
	portalURL = strings.TrimRight(*portal, "/")
	sharedSecret = *secret
	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开收银端日志库失败: %v", err)
	}
	defer st.Close()
	log.Printf("cashierd 已启动 %s，portal=%s，存储=%s", *addr, portalURL, st.Mode())
	log.Fatal(http.ListenAndServe(*addr, newMux()))
}

// newMux is exported to tests through the package's internal test package.
func newMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{
			"ok": true, "module": "cashierd", "portal": portalURL, "store": st.Mode(),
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
	mux.HandleFunc("POST /api/orders", handleOrder)
	mux.HandleFunc("POST /api/orders/{id}/pay", handlePay)
	mux.HandleFunc("GET /api/state", handleState)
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
		MachineID string `json:"machine_id"`
		Account   string `json:"account"`
		RoomType  string `json:"room_type"`
		Operator  string `json:"operator"`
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
	_ = st.Log(req.Operator, "checkin", req.MachineID, "ok", req.Account)
	httpx.WriteJSON(w, 200, out)
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID string `json:"machine_id"`
		Operator  string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/checkout", map[string]any{"machine_id": req.MachineID}, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("下机失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "checkout", req.MachineID, "ok", "")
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
		Account  string  `json:"account"`
		Amount   float64 `json:"amount"`
		Memo     string  `json:"memo"`
		Operator string  `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" || req.Amount <= 0 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "account 与 amount 必填"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/recharge", map[string]any{
		"amount": req.Amount, "memo": req.Memo,
	}, url.Values{"account": {req.Account}})
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("充值失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "recharge", req.Account, "ok", fmt.Sprintf("%.2f", req.Amount))
	httpx.WriteJSON(w, 200, out)
}

func handleOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductID string `json:"product_id"`
		MachineID string `json:"machine_id"`
		Account   string `json:"account"`
		Quantity  int    `json:"quantity"`
		Operator  string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProductID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "product_id 必填"})
		return
	}
	out, status, err := callJSON("POST", "/api/cashier/orders", map[string]any{
		"product_id": req.ProductID, "machine_id": req.MachineID,
		"account": req.Account, "quantity": req.Quantity,
	}, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("下单失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "order", req.ProductID, "ok", req.MachineID)
	httpx.WriteJSON(w, 200, out)
}

func handlePay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Channel  string `json:"channel"`
		Operator string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	channel := req.Channel
	if channel == "" {
		channel = "cash"
	}
	out, status, err := callJSON("POST", "/api/cashier/orders/"+url.PathEscape(r.PathValue("id"))+"/pay",
		map[string]any{"channel": channel}, nil)
	if err != nil || status != 200 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("收款失败: status=%d err=%v %v", status, err, out["error"])})
		return
	}
	_ = st.Log(req.Operator, "pay", r.PathValue("id"), "ok", channel)
	httpx.WriteJSON(w, 200, out)
}

// handleState aggregates the front-desk view from portald; unavailable modules
// degrade to empty lists instead of blocking the console.
func handleState(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machine_id")
	account := r.URL.Query().Get("account")
	state := map[string]any{"machines": []any{}, "sessions": []any{}, "products": []any{},
		"orders": []any{}, "member": nil, "audit_logs": []any{}, "operations": []any{}}
	for key, spec := range map[string]struct {
		path  string
		query url.Values
	}{
		"machines":   {"/api/cashier/machines", nil},
		"sessions":   {"/api/cashier/sessions", nil},
		"products":   {"/api/cashier/products", nil},
		"orders":     {"/api/cashier/orders", nil},
		"audit_logs": {"/api/cashier/audit-logs", url.Values{"machine_id": {machineID}}},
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
