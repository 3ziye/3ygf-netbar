package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerAPI(t *testing.T) {
	cfg := defaultConfig()
	g, err := NewGame(1, 42)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(g, cfg))
	defer srv.Close()

	// GET /api/levels
	resp, err := http.Get(srv.URL + "/api/levels")
	if err != nil {
		t.Fatal(err)
	}
	var levelsResp struct {
		OK     bool    `json:"ok"`
		Levels []Level `json:"levels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&levelsResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !levelsResp.OK || len(levelsResp.Levels) != 10 || levelsResp.Levels[9].ID != 10 {
		t.Fatalf("unexpected levels response: %+v", levelsResp)
	}

	// GET /api/version
	vresp, err := http.Get(srv.URL + "/api/version")
	if err != nil {
		t.Fatal(err)
	}
	var verResp map[string]any
	_ = json.NewDecoder(vresp.Body).Decode(&verResp)
	vresp.Body.Close()
	if verResp["ok"] != true || verResp["version"] != Version {
		t.Fatalf("unexpected version response: %+v", verResp)
	}

	// GET /api/state
	st := getState(t, srv.URL+"/api/state")
	if st.Level.ID != 1 || st.Status != statusPlaying || len(st.Board) != 7 {
		t.Fatalf("unexpected initial state: %+v", st)
	}

	post := func(path, body string) (int, map[string]any) {
		t.Helper()
		r, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(r.Body).Decode(&out)
		return r.StatusCode, out
	}

	// POST /api/start
	if code, out := post("/api/start", `{"level":2}`); code != 200 || out["ok"] != true {
		t.Fatalf("start level 2: %d %+v", code, out)
	} else if st, ok := out["state"].(map[string]any); !ok || st["moves_left"].(float64) != 15 {
		t.Fatalf("unexpected state after start: %+v", out)
	}
	if code, _ := post("/api/start", `{"level":99}`); code != 400 {
		t.Fatalf("unknown level should be 400, got %d", code)
	}
	if code, _ := post("/api/start", `not-json`); code != 400 {
		t.Fatalf("invalid JSON should be 400, got %d", code)
	}

	// POST /api/swap validation
	if code, _ := post("/api/swap", `{}`); code != 400 {
		t.Fatalf("missing coords should be 400, got %d", code)
	}
	if code, _ := post("/api/swap", `{"r1":0,"c1":0,"r2":0,"c2":2}`); code != 400 {
		t.Fatalf("non-adjacent swap should be 400, got %d", code)
	}
	if code, _ := post("/api/swap", `{"r1":0,"c1":0,"r2":-1,"c2":0}`); code != 400 {
		t.Fatalf("out-of-range swap should be 400, got %d", code)
	}
	if code, out := post("/api/swap", `{"r1":0,"c1":0,"r2":0,"c2":1}`); code != 200 || out["ok"] != true {
		t.Fatalf("adjacent swap should be 200: %d %+v", code, out)
	}

	// POST /api/restart
	if code, out := post("/api/restart", `{}`); code != 200 || out["ok"] != true {
		t.Fatalf("restart: %d %+v", code, out)
	}

	// static page
	page, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	buf := make([]byte, 1024)
	n, _ := page.Body.Read(buf)
	if page.StatusCode != 200 || !strings.Contains(string(buf[:n]), "<title>") {
		t.Fatalf("index page not served: status=%d body=%q", page.StatusCode, string(buf[:n]))
	}
}

func getState(t *testing.T, url string) State {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		OK    bool  `json:"ok"`
		State State `json:"state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatalf("state response not ok: %+v", out)
	}
	return out.State
}
