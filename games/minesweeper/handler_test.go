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
	g := NewGame(cfg.Rows, cfg.Cols, cfg.Mines)
	srv := httptest.NewServer(newHandler(g, cfg))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	var stateResp struct {
		OK    bool  `json:"ok"`
		State State `json:"state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&stateResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !stateResp.OK || stateResp.State.Rows != 9 || stateResp.State.Status != statusPlaying {
		t.Fatalf("unexpected state: %+v", stateResp)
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

	if code, out := post("/api/reveal", `{"row":4,"col":4}`); code != 200 || out["ok"] != true {
		t.Fatalf("reveal: %d %+v", code, out)
	}
	if code, out := post("/api/flag", `{"row":0,"col":0}`); code != 200 || out["ok"] != true {
		t.Fatalf("flag: %d %+v", code, out)
	}
	if code, _ := post("/api/reveal", `{}`); code != 400 {
		t.Fatalf("missing row/col should be 400, got %d", code)
	}
	if code, _ := post("/api/reveal", `not-json`); code != 400 {
		t.Fatalf("invalid JSON should be 400, got %d", code)
	}
	if code, out := post("/api/new", `{"rows":9,"cols":9,"mines":10}`); code != 200 || out["ok"] != true {
		t.Fatalf("new game: %d %+v", code, out)
	}
	if code, _ := post("/api/new", `{"rows":2,"cols":2,"mines":1}`); code != 400 {
		t.Fatalf("invalid size should be 400, got %d", code)
	}

	page, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	buf := make([]byte, 512)
	n, _ := page.Body.Read(buf)
	if page.StatusCode != 200 || !strings.Contains(string(buf[:n]), "<title>") {
		t.Fatalf("index page not served: status=%d body=%q", page.StatusCode, string(buf[:n]))
	}
}
