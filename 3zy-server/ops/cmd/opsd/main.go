// opsd implements the ops module: an adapter layer for gateway traffic control and NVR monitoring. Device inventory and traffic-control actions are persisted;
// production integrates with iKuai / ROS and Hikvision / Dahua APIs. SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"netbar-ops/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9106", "监听地址")
	dbPath := flag.String("db", "data/opsd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 opsd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "opsd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开设备数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "module": "opsd", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		status, err := st.Status()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, status)
	})
	mux.HandleFunc("POST /api/devices", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			Model  string `json:"model"`
			Addr   string `json:"addr"`
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Kind == "" {
			writeJSON(w, 400, map[string]any{"error": "id/kind 必填（gateway 或 nvr）"})
			return
		}
		if req.Status == "" {
			req.Status = "unknown"
		}
		if err := st.UpsertDevice(req.ID, req.Kind, req.Model, req.Addr, req.Status); err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/network", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			Action    string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Action == "" {
			writeJSON(w, 400, map[string]any{"error": "machine_id 与 action（allow/deny）必填"})
			return
		}
		event, err := st.RecordNetwork(req.MachineID, req.Action)
		if err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "event": event})
	})

	log.Printf("opsd 已启动 %s，存储=%s", *addr, st.Mode())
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
