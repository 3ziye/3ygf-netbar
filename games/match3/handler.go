package main

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
)

//go:embed all:renderer
var rendererFiles embed.FS

type startRequest struct {
	Level int `json:"level"`
}

type swapRequest struct {
	R1 *int `json:"r1"`
	C1 *int `json:"c1"`
	R2 *int `json:"r2"`
	C2 *int `json:"c2"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeState(w http.ResponseWriter, g *Game) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": g.State()})
}

func decodeBody(r *http.Request, out any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}

// newHandler serves the embedded renderer plus the Go game API. Shared by the
// Wails desktop app (main.go) and the headless stub (main_stub.go).
func newHandler(g *Game, cfg GameConfig) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": Version, "title": cfg.Title})
	})
	mux.HandleFunc("GET /api/levels", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "levels": defaultLevels})
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/start", func(w http.ResponseWriter, r *http.Request) {
		var req startRequest
		if err := decodeBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
			return
		}
		if err := g.StartLevel(req.Level); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/swap", func(w http.ResponseWriter, r *http.Request) {
		var req swapRequest
		if err := decodeBody(r, &req); err != nil || req.R1 == nil || req.C1 == nil || req.R2 == nil || req.C2 == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "r1, c1, r2, c2 are required"})
			return
		}
		if err := g.Swap(*req.R1, *req.C1, *req.R2, *req.C2); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/restart", func(w http.ResponseWriter, r *http.Request) {
		g.Restart()
		writeState(w, g)
	})
	sub, err := fs.Sub(rendererFiles, "renderer")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return mux
}
