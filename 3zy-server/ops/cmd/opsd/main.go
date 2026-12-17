// opsd implements the ops module: an adapter layer for gateway traffic control and NVR monitoring. Device inventory and traffic-control actions are persisted;
// production integrates with iKuai / ROS and Hikvision / Dahua APIs. SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"

	"netbar-common/config"
	"netbar-common/httpx"
	"netbar-ops/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9106", "监听地址")
	dbPath := flag.String("db", "data/opsd.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 opsd.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	config.Load(*configPath, "opsd.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开设备数据库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "module": "opsd", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		status, err := st.Status()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, status)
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
			httpx.WriteJSON(w, 400, map[string]any{"error": "id/kind 必填（gateway 或 nvr）"})
			return
		}
		if req.Status == "" {
			req.Status = "unknown"
		}
		if err := st.UpsertDevice(req.ID, req.Kind, req.Model, req.Addr, req.Status); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/network", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			Action    string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Action == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 与 action（allow/deny）必填"})
			return
		}
		event, err := st.RecordNetwork(req.MachineID, req.Action)
		if err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "event": event})
	})
	mux.HandleFunc("GET /api/network", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.NetworkEvents(r.URL.Query().Get("machine_id"))
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"events": list})
	})

	log.Printf("opsd 已启动 %s，存储=%s", *addr, st.Mode())
	log.Fatal(http.ListenAndServe(*addr, mux))
}
