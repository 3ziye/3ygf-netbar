// gamed implements the game module: game library, version publishing, and launch validation. Downloads and P2P are in the TODO.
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

	"netbar-game/internal/store"
)

var st *store.Store

func main() {
	addr := flag.String("addr", ":9104", "监听地址")
	dbPath := flag.String("db", "data/gamed.db", "SQLite 数据库路径")
	dsn := flag.String("dsn", "", "MySQL DSN，非空时优先（生产模式）")
	configPath := flag.String("config", "", "JSON 配置文件路径（默认取程序同目录 gamed.json；配置文件只对未在命令行显式给出的参数生效）")
	flag.Parse()
	loadConfig(*configPath, "gamed.json")

	var err error
	st, err = store.Open(*dbPath, *dsn)
	if err != nil {
		log.Fatalf("打开游戏库失败: %v", err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "module": "gamed", "store": st.Mode()})
	})
	mux.HandleFunc("GET /api/games", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.Games(r.URL.Query().Get("all") != "1")
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
	})
	mux.HandleFunc("POST /api/games", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID       string `json:"id"`
			Code     string `json:"code"`
			Name     string `json:"name"`
			Category string `json:"category"`
			Version  string `json:"version"`
			Ready    bool   `json:"ready"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Name == "" {
			writeJSON(w, 400, map[string]any{"error": "id/name 必填"})
			return
		}
		if req.Category == "" {
			req.Category = "未分类"
		}
		if req.Version == "" {
			req.Version = "1.0.0"
		}
		if err := st.UpsertGame(req.ID, req.Code, req.Name, req.Category, req.Version, req.Ready); err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/launch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			GameID string `json:"game_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.GameID == "" {
			writeJSON(w, 400, map[string]any{"error": "game_id 必填"})
			return
		}
		game, err := st.ValidateLaunch(req.GameID)
		if err != nil {
			writeJSON(w, 404, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "game": game})
	})
	// Batch-sync game assets from the IDC (called by portal after an incremental sync).
	mux.HandleFunc("POST /api/games/batch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Games []struct {
				ID       string `json:"id"`
				Code     string `json:"code"`
				Name     string `json:"name"`
				Version  string `json:"version"`
				Hash     string `json:"hash"`
				Size     int64  `json:"size"`
				Category string `json:"category"`
			} `json:"games"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		n := 0
		for _, g := range req.Games {
			if g.ID == "" {
				continue
			}
			if err := st.UpsertGameFromIDC(g.ID, g.Code, g.Name, g.Version, g.Hash, g.Size, g.Category); err != nil {
				writeJSON(w, 500, map[string]any{"error": err.Error()})
				return
			}
			n++
		}
		writeJSON(w, 200, map[string]any{"ok": true, "synced": n})
	})
	mux.HandleFunc("GET /api/games/versions", func(w http.ResponseWriter, r *http.Request) {
		list, err := st.GameVersions(r.URL.Query().Get("game_id"))
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"versions": list})
	})

	log.Printf("gamed 已启动 %s，存储=%s", *addr, st.Mode())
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
