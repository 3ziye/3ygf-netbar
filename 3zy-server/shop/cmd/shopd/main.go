// shopd implements the shop module: products, inventory, order placement, and order queries. SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"netbar-shop/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9102", "监听地址")
	dbPath := flag.String("db", "data/shopd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 shopd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "shopd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开商品数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "module": "shopd", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/products", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Products()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
	})
	mux.HandleFunc("POST /api/products", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID    string  `json:"id"`
			Name  string  `json:"name"`
			Price float64 `json:"price"`
			Stock int     `json:"stock"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Name == "" || req.Price <= 0 {
			writeJSON(w, 400, map[string]any{"error": "id/name/price 必填"})
			return
		}
		if err := st.UpsertProduct(req.ID, req.Name, req.Price, req.Stock); err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/orders", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ProductID string `json:"product_id"`
			MachineID string `json:"machine_id"`
			Quantity  int    `json:"quantity"`
			Account   string `json:"account"`
			PayMethod string `json:"pay_method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProductID == "" {
			writeJSON(w, 400, map[string]any{"error": "product_id 必填"})
			return
		}
		if req.Quantity <= 0 {
			req.Quantity = 1
		}
		order, err := st.Order(req.ProductID, req.MachineID, req.Quantity, req.Account, req.PayMethod)
		if err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "order": order})
	})
	mux.HandleFunc("GET /api/orders", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Orders(r.URL.Query().Get("machine_id"))
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"orders": list})
	})
	// Payment callback (WeChat / Alipay / balance / cash): idempotent; duplicate callbacks never charge twice.
	mux.HandleFunc("POST /api/orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Channel       string `json:"channel"`
			TransactionID string `json:"transaction_id"`
			Account       string `json:"account"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		if req.Channel == "" {
			req.Channel = "cash"
		}
		order, err := st.PayOrder(r.PathValue("id"), req.Channel, req.TransactionID, req.Account)
		if err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "order": order})
	})
	// Delivery: called by the frontend or the auto-delivery flow after payment completes.
	mux.HandleFunc("POST /api/orders/{id}/deliver", func(w http.ResponseWriter, r *http.Request) {
		order, err := st.DeliverOrder(r.PathValue("id"))
		if err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "order": order})
	})

	// ---------------------------------------------------------------- Members
	mux.HandleFunc("GET /api/stats/daily", handleDailyStats)
	mux.HandleFunc("GET /api/members", func(w http.ResponseWriter, r *http.Request) {
		account := r.URL.Query().Get("account")
		if account != "" {
			m, err := st.Member(account)
			if err != nil {
				writeJSON(w, 404, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]any{"member": m})
			return
		}
		list, err := st.Members()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"members": list})
	})
	// Create a member card / update a member profile.
	mux.HandleFunc("POST /api/members", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Account string  `json:"account"`
			Name    string  `json:"name"`
			Level   string  `json:"level"`
			Balance float64 `json:"balance"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Account == "" {
			writeJSON(w, 400, map[string]any{"error": "account 必填"})
			return
		}
		m, err := st.UpsertMember(req.Account, req.Name, req.Level, req.Balance)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "member": m})
	})
	// Recharge.
	mux.HandleFunc("POST /api/members/{account}/recharge", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Amount float64 `json:"amount"`
			Memo   string  `json:"memo"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		m, err := st.Recharge(r.PathValue("account"), req.Amount, req.Memo)
		if err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "member": m})
	})
	// Charge (called by billing settlement or when an order is paid with balance).
	mux.HandleFunc("POST /api/members/{account}/consume", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Amount float64 `json:"amount"`
			Memo   string  `json:"memo"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		m, err := st.Consume(r.PathValue("account"), req.Amount, req.Memo)
		if err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "member": m})
	})
	mux.HandleFunc("GET /api/members/{account}/transactions", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.MemberTransactions(r.PathValue("account"))
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"transactions": list})
	})

	log.Printf("shopd 已启动 %s，存储=%s", *addr, st.Mode())
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleDailyStats returns the shop totals for a day (?date=YYYY-MM-DD, defaults to today), for portald to report IDC operations metrics.
func handleDailyStats(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	out, err := st.DailyStats(date)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, out)
}

// loadConfig reads a JSON config file and applies its entries to the corresponding flags.
// Precedence: explicit CLI flags > config file > flag defaults.
// If path is empty, defaultName in the executable's directory is used; a missing file is silently skipped (works out of the box).
// Relative paths in the config file are resolved against the working directory at startup.
func loadConfig(path, defaultName string) {
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		path = filepath.Join(filepath.Dir(exe), defaultName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("读取配置文件 %s 失败: %v", path, err)
		}
		return
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		log.Printf("配置文件 %s 格式错误（应为 JSON 对象）: %v", path, err)
		return
	}
	explicit := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	applied := 0
	for k, v := range m {
		if explicit[k] {
			continue // explicitly set on the CLI; do not override
		}
		f := flag.Lookup(k)
		if f == nil {
			log.Printf("配置文件包含未知配置项 %q，已忽略", k)
			continue
		}
		s := ""
		switch t := v.(type) {
		case string:
			s = t
		case bool:
			s = fmt.Sprintf("%t", t)
		case float64:
			s = fmt.Sprintf("%v", t)
		default:
			b, _ := json.Marshal(v)
			s = string(b)
		}
		if err := flag.Set(k, s); err != nil {
			log.Printf("配置项 %s 设置失败: %v", k, err)
			continue
		}
		applied++
	}
	log.Printf("已加载配置文件 %s（生效 %d 项）", path, applied)
}
