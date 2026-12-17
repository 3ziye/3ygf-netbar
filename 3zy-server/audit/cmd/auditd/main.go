// auditd handles audit integration: receives identity verification results from the cashier, persists them, and queues them for reporting to the regulator.
// SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"netbar-audit/internal/store"
	"netbar-common/config"
	"netbar-common/httpx"
)

// maxAttempts caps reporting retries; beyond this limit an entry is marked failed and no longer retried.
const maxAttempts = 3

var st *store.Store

// Reporting target: an HTTP address connects to the designated local system; otherwise output goes to a local JSONL file.
var (
	reportTarget   = flag.String("report-target", "data/reports.jsonl", "上报目标：监管系统 URL 或本地 JSONL 文件路径")
	reportInterval = flag.Duration("report-interval", 30*time.Second, "上报 worker 轮询间隔")
)

func main() {
	addr := flag.String("addr", ":9107", "监听地址")
	dbPath := flag.String("db", "data/auditd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 auditd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	config.Load(*configPath, "auditd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开审计数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "module": "auditd", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		pending, _ := st.PendingReports()
		httpx.WriteJSON(w, 200, map[string]any{
			"realname_required": true,
			"pending_reports":   len(pending),
			"target":            "local-audit（正式版对接当地指定系统）",
			"source":            "auditd",
		})
	})
	mux.HandleFunc("POST /api/identity", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			Account   string `json:"account"`
			RealName  string `json:"real_name"`
			IDNumber  string `json:"id_number"`
			Verified  bool   `json:"verified"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.IDNumber == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 与 id_number 必填"})
			return
		}
		entry, err := st.SaveIdentity(req.MachineID, req.Account, req.RealName, req.IDNumber, req.Verified)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "log": entry})
	})
	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Logs(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"logs": list})
	})
	// Usage records (check-in/check-out) forwarded by portald.
	mux.HandleFunc("POST /api/session-log", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string  `json:"machine_id"`
			Account   string  `json:"account"`
			Action    string  `json:"action"`
			Charged   float64 `json:"charged"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
			return
		}
		entry, err := st.SaveSessionLog(req.MachineID, req.Account, req.Action, req.Charged)
		if err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "log": entry})
	})
	mux.HandleFunc("GET /api/session-logs", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.SessionLogs(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"logs": list})
	})
	mux.HandleFunc("GET /api/reports/pending", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.PendingReports()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"reports": list})
	})
	mux.HandleFunc("GET /api/reports/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := st.ReportStats()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"stats": stats})
	})
	// Manually trigger one reporting pass (useful for testing and manual backfill).
	mux.HandleFunc("POST /api/reports/flush", func(w http.ResponseWriter, r *http.Request) {
		n, err := reportOnce()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "reported": n})
	})

	// Reporting worker: periodically consumes report_queue and submits to the designated local system.
	go reportWorker()

	log.Printf("auditd 已启动 %s，存储=%s，上报目标=%s", *addr, st.Mode(), *reportTarget)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// reportOnce consumes pending entries from the queue and returns the number successfully reported.
// When the target is a local file, write to it directly (demo); production replaces this with the local system's HTTP API.
func reportOnce() (int, error) {
	count := 0
	for i := 0; i < 20; i++ {
		entry, err := st.NextReport()
		if err != nil {
			return count, err
		}
		if entry == nil {
			break
		}
		if err := submitReport(entry); err != nil {
			log.Printf("上报 %s 失败: %v", entry.QueueID, err)
			if err := st.MarkReportFailed(entry.QueueID, maxAttempts); err != nil {
				return count, err
			}
			continue
		}
		if err := st.MarkReported(entry.QueueID); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// submitReport submits one identity record to the reporting target.
func submitReport(e *store.ReportEntry) error {
	payload := map[string]any{
		"log_id": e.LogID, "machine_id": e.Machine, "account": e.Account,
		"real_name": e.RealName, "id_masked": e.IDMasked, "verified": e.Verified,
		"created_at": e.Created,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if strings.HasPrefix(*reportTarget, "http://") || strings.HasPrefix(*reportTarget, "https://") {
		resp, err := http.Post(*reportTarget, "application/json", bytes.NewReader(body))
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("上报接口返回 HTTP %d", resp.StatusCode)
		}
		return nil
	}
	// Local file mode: append one JSON line, for demos and manual verification.
	if err := os.MkdirAll(filepath.Dir(*reportTarget), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(*reportTarget, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(body, '\n'))
	return err
}

// reportWorker reports periodically (one round every 30 seconds by default).
func reportWorker() {
	t := time.NewTicker(*reportInterval)
	defer t.Stop()
	for range t.C {
		if n, err := reportOnce(); err == nil && n > 0 {
			log.Printf("审计上报完成 %d 条", n)
		}
	}
}
