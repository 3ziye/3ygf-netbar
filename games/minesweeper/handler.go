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

type apiRequest struct {
	Row   *int `json:"row"`
	Col   *int `json:"col"`
	Rows  int  `json:"rows"`
	Cols  int  `json:"cols"`
	Mines int  `json:"mines"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeState(w http.ResponseWriter, g *Game) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": g.State()})
}

func decodeBody(r *http.Request, out *apiRequest) error {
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
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/new", func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := decodeBody(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON body"})
			return
		}
		if req.Rows == 0 && req.Cols == 0 && req.Mines == 0 {
			g.Reset()
		} else if err := g.Configure(req.Rows, req.Cols, req.Mines); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/reveal", func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := decodeBody(r, &req); err != nil || req.Row == nil || req.Col == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "row and col are required"})
			return
		}
		if err := g.Reveal(*req.Row, *req.Col); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeState(w, g)
	})
	mux.HandleFunc("POST /api/flag", func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := decodeBody(r, &req); err != nil || req.Row == nil || req.Col == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "row and col are required"})
			return
		}
		if err := g.Flag(*req.Row, *req.Col); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeState(w, g)
	})
	sub, err := fs.Sub(rendererFiles, "renderer")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return mux
}
