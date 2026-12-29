package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func resetRelay(t *testing.T) {
	t.Helper()
	old := relayReg
	relayReg = newRelayRegistry()
	t.Cleanup(func() { relayReg = old })
}

func resetRelayTokens(t *testing.T, tokens map[string]string) {
	t.Helper()
	setupCodeTest(t)
	for serverID, token := range tokens {
		if err := st.SaveServerToken(serverID, token); err != nil {
			t.Fatal(err)
		}
	}
}

func doRelayRequest(t *testing.T, h http.HandlerFunc, method, target, body, token string, pathValues map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	if token != "" {
		req.Header.Set("X-Server-Token", token)
	}
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	rr := httptest.NewRecorder()
	h(rr, req)
	return rr
}

func TestRelayAnnounceAndPeers(t *testing.T) {
	resetRelay(t)
	resetRelayTokens(t, map[string]string{"layer3-01": "tok-a"})

	// Missing token is rejected.
	rr := doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01","addr":"http://127.0.0.1:22004","packages":["g1@h1"]}`, "", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("announce without token = %d, want 401", rr.Code)
	}

	// Invalid addr / missing fields are rejected.
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01","addr":"127.0.0.1:22004","packages":["g1@h1"]}`, "tok-a", nil)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("announce invalid addr = %d, want 400", rr.Code)
	}
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01"}`, "tok-a", nil)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("announce missing addr = %d, want 400", rr.Code)
	}

	// Valid announce with duplicate packages.
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01","addr":"http://127.0.0.1:22004/","packages":["g1@h1","g1@h1","g2@h2"]}`, "tok-a", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("announce = %d body=%s", rr.Code, rr.Body.String())
	}
	var ann map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &ann)
	if ann["ok"] != true || ann["nodes"] != float64(1) {
		t.Fatalf("unexpected announce response: %+v", ann)
	}

	// Second node from another store.
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-02","addr":"http://127.0.0.1:22014","packages":["g2@h2"]}`, "tok-a", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("other server with wrong token = %d, want 401", rr.Code)
	}
	if err := st.SaveServerToken("layer3-02", "tok-b"); err != nil {
		t.Fatal(err)
	}
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-02","addr":"http://127.0.0.1:22014","packages":["g2@h2"]}`, "tok-b", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("announce node 2 = %d", rr.Code)
	}

	// Peers: filter by game (with and without @hash) and exclude self.
	rr = doRelayRequest(t, handleRelayPeers, "GET", "/api/server/relay/peers?exclude=layer3-01&game=g2@h2", "", "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("peers = %d", rr.Code)
	}
	var peers struct {
		Peers []RelayNode `json:"peers"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &peers)
	if len(peers.Peers) != 1 || peers.Peers[0].ServerID != "layer3-02" || peers.Peers[0].Addr != "http://127.0.0.1:22014" {
		t.Fatalf("peers(g2@h2 exclude 01) = %+v", peers.Peers)
	}
	rr = doRelayRequest(t, handleRelayPeers, "GET", "/api/server/relay/peers?game=g1", "", "", nil)
	_ = json.Unmarshal(rr.Body.Bytes(), &peers)
	if len(peers.Peers) != 1 || peers.Peers[0].ServerID != "layer3-01" {
		t.Fatalf("peers(game g1) = %+v", peers.Peers)
	}
	rr = doRelayRequest(t, handleRelayPeers, "GET", "/api/server/relay/peers?game=missing@x", "", "", nil)
	_ = json.Unmarshal(rr.Body.Bytes(), &peers)
	if len(peers.Peers) != 0 {
		t.Fatalf("peers(missing) = %+v", peers.Peers)
	}

	// Announcing again replaces the node's package list.
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01","addr":"http://127.0.0.1:22004","packages":["g3@h3"]}`, "tok-a", nil)
	if rr.Code != http.StatusOK || relayReg.nodeCount() != 2 {
		t.Fatalf("re-announce failed: %d nodes=%d", rr.Code, relayReg.nodeCount())
	}
}

func TestRelayPieceProxyAndFallback(t *testing.T) {
	resetRelay(t)
	resetRelayTokens(t, map[string]string{"layer3-01": "tok-a", "layer3-02": "tok-b"})

	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/piece/game-1/0" && r.URL.Query().Get("chunk") == "4" {
			_, _ = w.Write([]byte("abcd"))
			return
		}
		http.Error(w, "missing", http.StatusNotFound)
	}))
	defer peer.Close()
	// Candidate layer3-01 always fails; candidate layer3-02 succeeds.
	badPeer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "broken", http.StatusInternalServerError)
	}))
	defer badPeer.Close()

	rr := doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-01","addr":"`+badPeer.URL+`","packages":["game-1@hash1"]}`, "tok-a", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("announce bad peer = %d", rr.Code)
	}
	rr = doRelayRequest(t, handleRelayAnnounce, "POST", "/api/server/relay/announce",
		`{"server_id":"layer3-02","addr":"`+peer.URL+`","packages":["game-1@hash1"]}`, "tok-b", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("announce good peer = %d", rr.Code)
	}

	// Excluding layer3-01 leaves only layer3-02 (the healthy peer).
	rr = doRelayRequest(t, handleRelayPiece, "GET",
		"/api/server/relay/piece/game-1/0?chunk=4&hash=hash1&exclude=layer3-01", "",
		"", map[string]string{"gameID": "game-1", "idx": "0"})
	if rr.Code != http.StatusOK || rr.Body.String() != "abcd" || rr.Header().Get("X-Relay-Node") != "layer3-02" {
		t.Fatalf("relayed piece = %d body=%q node=%q", rr.Code, rr.Body.String(), rr.Header().Get("X-Relay-Node"))
	}
	// Excluding layer3-02 leaves only the failing peer -> 502.
	rr = doRelayRequest(t, handleRelayPiece, "GET",
		"/api/server/relay/piece/game-1/0?chunk=4&hash=hash1&exclude=layer3-02", "",
		"", map[string]string{"gameID": "game-1", "idx": "0"})
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("all candidates failed = %d, want 502", rr.Code)
	}
	// Unknown game has no peer candidate -> 503.
	rr = doRelayRequest(t, handleRelayPiece, "GET",
		"/api/server/relay/piece/game-missing/0?chunk=4&hash=hash1&exclude=layer3-01", "",
		"", map[string]string{"gameID": "game-missing", "idx": "0"})
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("unknown game piece = %d, want 503", rr.Code)
	}
	// Relay falls back to layer3-02 when the first candidate (layer3-01) fails.
	rr = doRelayRequest(t, handleRelayPiece, "GET",
		"/api/server/relay/piece/game-1/0?chunk=4&hash=hash1&exclude=layer3-99", "",
		"", map[string]string{"gameID": "game-1", "idx": "0"})
	if rr.Code != http.StatusOK || rr.Body.String() != "abcd" || rr.Header().Get("X-Relay-Node") != "layer3-02" {
		t.Fatalf("fallback relayed piece = %d body=%q", rr.Code, rr.Body.String())
	}
	if relayReg.relayed != 2 || relayReg.byNode["layer3-02"] != 2 {
		t.Fatalf("relay counters = %d %+v", relayReg.relayed, relayReg.byNode)
	}
	rr = doRelayRequest(t, handleRelayPeers, "GET", "/api/server/relay/peers?exclude=layer3-01&game=game-1@hash1", "", "", nil)
	var listed struct {
		Peers []RelayNode `json:"peers"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listed)
	if len(listed.Peers) != 1 || listed.Peers[0].ServerID != "layer3-02" {
		t.Fatalf("peers = %+v", listed.Peers)
	}

	// Bad idx -> 400.
	rr = doRelayRequest(t, handleRelayPiece, "GET", "/api/server/relay/piece/game-1/x", "", "",
		map[string]string{"gameID": "game-1", "idx": "x"})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("bad idx = %d, want 400", rr.Code)
	}

	// Status reports nodes and relay counters.
	rr = doRelayRequest(t, handleRelayStatus, "GET", "/api/server/relay/status", "", "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var status struct {
		Role        string           `json:"role"`
		Nodes       []RelayNode      `json:"nodes"`
		Relayed     int64            `json:"relayed_total"`
		ByNode      map[string]int64 `json:"by_node"`
		LastRelayAt string           `json:"last_relay_at"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &status)
	if status.Role != "relay" || len(status.Nodes) != 2 || status.Relayed != 2 || status.ByNode["layer3-02"] != 2 || status.LastRelayAt == "" {
		t.Fatalf("unexpected relay status: %+v", status)
	}
}
