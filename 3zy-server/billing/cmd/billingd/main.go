// billingd handles check-in/check-out, pricing, and time-based charging. SQLite (transitional) or MySQL storage, switchable via config.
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

	"netbar-billing/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9101", "监听地址")
	dbPath := flag.String("db", "data/billingd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 billingd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "billingd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开计费数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "module": "billingd", "store": st.Mode()})
	})
	mux.HandleFunc("POST /api/checkin", handleCheckin)
	mux.HandleFunc("GET /api/session", handleSession)
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.ActiveSessions()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"sessions": list, "count": len(list)})
	})
	mux.HandleFunc("POST /api/checkout", handleCheckout)
	mux.HandleFunc("GET /api/transactions", handleTransactions)
	mux.HandleFunc("GET /api/rules", handleRules)
	mux.HandleFunc("POST /api/rules", handleUpsertRule)
	// Billing details (persisted per minute) and alerts (low balance / low time).
	mux.HandleFunc("GET /api/stats/daily", handleDailyStats)
	mux.HandleFunc("GET /api/details", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Details(r.URL.Query().Get("session_id"), r.URL.Query().Get("machine_id"))
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"details": list})
	})
	mux.HandleFunc("GET /api/alerts", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Alerts(r.URL.Query().Get("machine_id"))
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"alerts": list})
	})
	// Manually trigger one billing tick (useful for testing and backfilling).
	mux.HandleFunc("POST /api/tick", func(w http.ResponseWriter, r *http.Request) {
		details, alerts, err := st.Tick()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "details": details, "alerts": alerts})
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
		MachineID string  `json:"machine_id"`
		Account   string  `json:"account"`
		Balance   float64 `json:"balance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
		writeJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	if req.Account == "" {
		req.Account = "guest"
	}
	if req.Balance <= 0 {
		req.Balance = 28.5 // demo balance; production queries the member balance from shopd.
	}
	sess, err := st.Checkin(req.MachineID, req.Account, req.Balance)
	if err != nil {
		writeJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "session": sess})
}

func handleSession(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machine_id")
	if machineID == "" {
		writeJSON(w, 400, map[string]any{"error": "machine_id 必填"})
		return
	}
	sess, err := st.ActiveSession(machineID)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	if sess == nil {
		writeJSON(w, 404, map[string]any{"error": "机位 " + machineID + " 无进行中的会话"})
		return
	}
	writeJSON(w, 200, sess)
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
		MachineID string `json:"machine_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	if req.SessionID == "" && req.MachineID != "" {
		sess, err := st.ActiveSession(req.MachineID)
		if err == nil && sess != nil {
			req.SessionID = sess.ID
		}
	}
	if req.SessionID == "" {
		writeJSON(w, 400, map[string]any{"error": "session_id 或 machine_id 必填"})
		return
	}
	sess, err := st.Checkout(req.SessionID)
	if err != nil {
		writeJSON(w, 409, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "session": sess})
}

func handleTransactions(w http.ResponseWriter, r *http.Request) {
	list, err := st.ListTransactions(r.URL.Query().Get("machine_id"))
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"transactions": list})
}

func handleRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"rules": []map[string]any{
		{"id": "rule-standard", "name": "标准时段", "hourly_price": 5.0, "active": 1},
	}})
}

func handleUpsertRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		HourlyPrice float64 `json:"hourly_price"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Name == "" || req.HourlyPrice <= 0 {
		writeJSON(w, 400, map[string]any{"error": "id/name/hourly_price 必填"})
		return
	}
	if err := st.UpsertRule(req.ID, req.Name, req.HourlyPrice); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleDailyStats returns billing totals for a day (?date=YYYY-MM-DD, defaults to today), for portald to report IDC operations metrics.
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
