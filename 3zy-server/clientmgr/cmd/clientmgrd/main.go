// clientmgrd implements the clientmgr module: machine list, online status, heartbeat, and remote commands.
// SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"netbar-clientmgr/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9103", "监听地址")
	dbPath := flag.String("db", "data/clientmgrd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 clientmgrd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "clientmgrd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开客户机数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "module": "clientmgrd", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/machines", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Machines()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
	})
	mux.HandleFunc("POST /api/machines/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			IP        string `json:"ip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			writeJSON(w, 400, map[string]any{"error": "machine_id 必填"})
			return
		}
		if err := st.Heartbeat(req.MachineID, req.IP); err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/commands", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID        string          `json:"id"`
			MachineID string          `json:"machine_id"`
			Action    string          `json:"action"`
			Payload   json.RawMessage `json:"payload"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Action == "" {
			writeJSON(w, 400, map[string]any{"error": "machine_id 与 action 必填"})
			return
		}
		payload := "{}"
		if len(req.Payload) > 0 {
			payload = string(req.Payload)
		}
		cmd, err := st.CreateCommand(req.ID, req.MachineID, req.Action, payload)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "command": cmd})
	})
	mux.HandleFunc("GET /api/commands", func(w http.ResponseWriter, r *http.Request) {
		machineID := r.URL.Query().Get("machine_id")
		status := r.URL.Query().Get("status")
		if machineID == "" && status == "" {
			writeJSON(w, 400, map[string]any{"error": "machine_id 或 status 必填"})
			return
		}
		// With status, filter by status; with machine_id alone, return the full command history for that machine (including results).
		list, err := st.Commands(machineID, status)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"commands": list})
	})
	mux.HandleFunc("POST /api/commands/{id}/ack", func(w http.ResponseWriter, r *http.Request) {
		if err := st.AckCommand(r.PathValue("id")); err != nil {
			writeJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	// Command execution result write-back: done / failed plus a result message.
	mux.HandleFunc("POST /api/commands/{id}/result", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Result  string `json:"result"`
			Success bool   `json:"success"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		if err := st.CompleteCommand(r.PathValue("id"), req.Result, req.Success); err != nil {
			writeJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})

	log.Printf("clientmgrd 已启动 %s，存储=%s", *addr, st.Mode())
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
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
