// clientmgrd implements the clientmgr module: machine list, online status, heartbeat, and remote commands.
// SQLite (transitional) or MySQL storage, switchable via config.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"

	clientmgrver "clientmgrd"
	"clientmgrd/internal/store"
	"netbar-common/config"
	"netbar-common/httpx"
)

var st *store.Store

type clientmgrConfig struct {
	Addr string `json:"addr"`
	DB   string `json:"db"`
	DSN  string `json:"dsn"`
}

func main() {
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 clientmgrd.json）")
	checkConfig := flag.Bool("check-config", false, "仅校验配置并退出，不启动服务")
	flag.Parse()
	var cfg clientmgrConfig
	if err := config.Defaults("clientmgrd", &cfg); err != nil {
		log.Fatalf("加载默认配置失败: %v", err)
	}
	if *checkConfig {
		if err := config.Check("clientmgrd", *configPath, "clientmgrd.json", &cfg); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}
	if err := config.Load(*configPath, "clientmgrd.json", &cfg); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	var err error
	st, err = store.Open(cfg.DB, cfg.DSN)
	if err != nil {
		log.Fatalf("打开客户机数据库失败: %v", err)
	}
	defer st.Close()

	mux := newMux(st)
	log.Printf("clientmgrd 已启动 %s，存储=%s", cfg.Addr, st.Mode())
	log.Fatal(http.ListenAndServe(cfg.Addr, httpx.Wrap("clientmgrd", mux)))
}

func newMux(s *store.Store) *http.ServeMux {
	mux := http.NewServeMux()
	httpx.RegisterHealth(mux, "clientmgrd", clientmgrver.Version, map[string]any{"store": s.Mode()})
	httpx.RegisterMetrics(mux, "clientmgrd", clientmgrver.Version)
	mux.HandleFunc("GET /api/machines", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Machines()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, list)
	})
	mux.HandleFunc("POST /api/machines/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			IP        string `json:"ip"`
			Version   string `json:"version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 必填"})
			return
		}
		if err := s.Heartbeat(req.MachineID, req.IP, req.Version); err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/commands", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID        string          `json:"id"`
			MachineID string          `json:"machine_id"`
			Action    string          `json:"action"`
			Payload   json.RawMessage `json:"payload"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MachineID == "" || req.Action == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 与 action 必填"})
			return
		}
		payload := "{}"
		if len(req.Payload) > 0 {
			payload = string(req.Payload)
		}
		cmd, err := s.CreateCommand(req.ID, req.MachineID, req.Action, payload)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "command": cmd})
	})
	mux.HandleFunc("GET /api/commands", func(w http.ResponseWriter, r *http.Request) {
		machineID := r.URL.Query().Get("machine_id")
		status := r.URL.Query().Get("status")
		if machineID == "" && status == "" {
			httpx.WriteJSON(w, 400, map[string]any{"error": "machine_id 或 status 必填"})
			return
		}
		// With status, filter by status; with machine_id alone, return the full command history for that machine (including results).
		list, err := s.Commands(machineID, status)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"commands": list})
	})
	mux.HandleFunc("GET /api/commands/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := s.CommandStats()
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, stats)
	})
	mux.HandleFunc("POST /api/commands/{id}/ack", func(w http.ResponseWriter, r *http.Request) {
		if err := s.AckCommand(r.PathValue("id")); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	// Command execution result write-back: done / failed plus a result message.
	mux.HandleFunc("POST /api/commands/{id}/result", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Result  string `json:"result"`
			Success bool   `json:"success"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		if err := s.CompleteCommand(r.PathValue("id"), req.Result, req.Success); err != nil {
			httpx.WriteJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	return mux
}
