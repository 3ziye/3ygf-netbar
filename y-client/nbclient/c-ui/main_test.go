//go:build wails

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBridgeRequestPropagatesErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"程序文件不存在","code":"E_FILE_MISSING"}`))
	}))
	defer srv.Close()
	ui := &clientUI{httpClient: srv.Client()}
	res := ui.request(srv.URL, http.MethodPost, "/api/games/launch", map[string]any{"game_id": "g1"}, "tok")
	if ok, _ := res["ok"].(bool); ok {
		t.Fatal("failed request must not be ok")
	}
	if res["code"] != "E_FILE_MISSING" || !strings.Contains(fmt.Sprint(res["error"]), "[E_FILE_MISSING]") {
		t.Fatalf("error code not propagated: %+v", res)
	}
}
