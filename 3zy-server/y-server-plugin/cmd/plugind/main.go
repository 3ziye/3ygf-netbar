// plugind 补丁与营销服务（3zy-server/y-server-plugin）。
//
// 职责：补丁配置下发代理、网吧客户端广告位与营销活动内容维护、营销汇总查询。
// 按 v0.2.0 架构，补丁服务独立于 portal 的四块核心业务汇总
// （y-server-cashier / y-server-clientmgr / y-server-diskless / y-server-resource-layer3），
// 其广告位与补丁触达数据由 IDC「营销」模块汇总展示。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"netbar-common/config"
	"netbar-common/httpclient"
	"netbar-common/httpx"
	pluginver "netbar-plugin"
)

type pluginConfig struct {
	Addr    string   `json:"addr"`
	Portald string   `json:"portald"`
	AdSlots []adSlot `json:"ad_slots"`
}

type adSlot struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Placement string `json:"placement"`
	Content   string `json:"content"`
	Status    string `json:"status"`
}

type server struct {
	cfg     pluginConfig
	mu      sync.RWMutex
	slots   []adSlot
	client  *http.Client
	started string
}

func newServer(cfg pluginConfig) *server {
	return &server{
		cfg:     cfg,
		slots:   append([]adSlot(nil), cfg.AdSlots...),
		client:  httpclient.NoProxy(2 * time.Second),
		started: time.Now().UTC().Format(time.RFC3339),
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]any{
			"ok": true, "service": "plugind", "version": pluginver.Version,
			"started_at": s.started,
		})
	})
	// 补丁配置代理：客户端补丁通道统一经 portal 取 IDC 配置，这里提供同源镜像便于营销统计。
	mux.HandleFunc("GET /api/patches/config", func(w http.ResponseWriter, r *http.Request) {
		url := strings.TrimRight(s.cfg.Portald, "/") + "/api/patches/config"
		resp, err := s.client.Get(url)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(raw)
	})
	// 广告位与营销汇总：IDC「营销」模块的数据来源。
	mux.HandleFunc("GET /api/marketing/overview", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		slots := append([]adSlot(nil), s.slots...)
		s.mu.RUnlock()
		active := 0
		for _, slot := range slots {
			if slot.Status == "active" || slot.Status == "online" {
				active++
			}
		}
		httpx.WriteJSON(w, 200, map[string]any{
			"generated_at": time.Now().UTC().Format(time.RFC3339),
			"version":      pluginver.Version,
			"total_slots":  len(slots),
			"active_slots": active,
			"ad_slots":     slots,
		})
	})
	mux.HandleFunc("POST /api/marketing/ad-slots", func(w http.ResponseWriter, r *http.Request) {
		var req adSlot
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
			httpx.WriteJSON(w, 400, map[string]any{"ok": false, "error": "id 必填且请求体必须为 JSON"})
			return
		}
		if req.Status == "" {
			req.Status = "idle"
		}
		s.mu.Lock()
		found := false
		for i := range s.slots {
			if s.slots[i].ID == req.ID {
				s.slots[i] = req
				found = true
				break
			}
		}
		if !found {
			s.slots = append(s.slots, req)
		}
		s.mu.Unlock()
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	})
	return mux
}

func main() {
	cfg := pluginConfig{Addr: ":9106", Portald: "http://127.0.0.1:19001"}
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 y-server-plugin.json）")
	flag.Parse()
	if err := config.Load(*configPath, "y-server-plugin.json", &cfg); err != nil {
		panic(fmt.Sprintf("加载配置失败: %v", err))
	}
	srv := newServer(cfg)
	log.Printf("plugind %s 监听 %s（portal=%s 广告位=%d）", pluginver.Version, cfg.Addr, cfg.Portald, len(srv.slots))
	httpSrv := &http.Server{Addr: cfg.Addr, Handler: srv.routes(), ReadHeaderTimeout: 10 * time.Second}
	if err := httpSrv.ListenAndServe(); err != nil {
		panic(err)
	}
}
