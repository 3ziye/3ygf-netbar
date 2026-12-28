package layer

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"netbar-common/httpclient"
)

func makeGameZip(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

// fakeIDC simulates y-IDC: manifest + files + server login + the P2P relay endpoints.
type fakeIDC struct {
	mu       sync.Mutex
	packages []GamePackage
	files    map[string][]byte
	tokens   map[string]string
	nodes    map[string]RelayNode
	relayed  int
	server   *httptest.Server
}

func newFakeIDC(t *testing.T) *fakeIDC {
	t.Helper()
	f := &fakeIDC{files: map[string][]byte{}, tokens: map[string]string{}, nodes: map[string]RelayNode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/server/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"server_id"`
			Secret   string `json:"secret"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.tokens[req.ServerID] = "tok-" + req.ServerID
		f.mu.Unlock()
		writeTestJSON(w, 200, map[string]any{"ok": true, "token": "tok-" + req.ServerID})
	})
	mux.HandleFunc("GET /api/game-packages/config", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		pkgs := append([]GamePackage(nil), f.packages...)
		f.mu.Unlock()
		writeTestJSON(w, 200, PackageConfig{GeneratedAt: time.Now().UTC().Format(time.RFC3339), ChunkSize: 4, Packages: pkgs})
	})
	mux.HandleFunc("GET /api/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		f.mu.Lock()
		data, ok := f.files[id]
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, id, time.Time{}, bytes.NewReader(data))
	})
	mux.HandleFunc("POST /api/server/relay/announce", func(w http.ResponseWriter, r *http.Request) {
		var node RelayNode
		if err := json.NewDecoder(r.Body).Decode(&node); err != nil || node.ServerID == "" || node.Addr == "" {
			writeTestJSON(w, 400, map[string]string{"error": "bad announce"})
			return
		}
		f.mu.Lock()
		token := f.tokens[node.ServerID]
		if token == "" || r.Header.Get("X-Server-Token") != token {
			f.mu.Unlock()
			writeTestJSON(w, 401, map[string]string{"error": "bad token"})
			return
		}
		f.nodes[node.ServerID] = node
		f.mu.Unlock()
		writeTestJSON(w, 200, map[string]any{"ok": true, "nodes": len(f.peerSnapshot("", ""))})
	})
	mux.HandleFunc("GET /api/server/relay/peers", func(w http.ResponseWriter, r *http.Request) {
		peers := f.peerSnapshot(r.URL.Query().Get("exclude"), r.URL.Query().Get("game"))
		writeTestJSON(w, 200, map[string]any{"ok": true, "peers": peers})
	})
	mux.HandleFunc("GET /api/server/relay/piece/{gameID}/{idx}", func(w http.ResponseWriter, r *http.Request) {
		gameID, idx := r.PathValue("gameID"), r.PathValue("idx")
		hash := r.URL.Query().Get("hash")
		exclude := r.URL.Query().Get("exclude")
		tag := gameID
		if hash != "" {
			tag = gameID + "@" + hash
		}
		candidates := f.peerSnapshot(exclude, tag)
		client := httpclient.NoProxy(5 * time.Second)
		var lastErr string
		for _, node := range candidates {
			target := fmt.Sprintf("%s/api/piece/%s/%s?chunk=%s", node.Addr, gameID, idx, r.URL.Query().Get("chunk"))
			resp, err := client.Get(target)
			if err != nil {
				lastErr = err.Error()
				continue
			}
			data, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				lastErr = fmt.Sprintf("peer %s HTTP %d", node.ServerID, resp.StatusCode)
				continue
			}
			f.mu.Lock()
			f.relayed++
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Relay-Node", node.ServerID)
			_, _ = w.Write(data)
			return
		}
		writeTestJSON(w, 502, map[string]any{"ok": false, "error": "relay failed: " + lastErr})
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func testNodeHasGame(node RelayNode, game string) bool {
	for _, pkg := range node.Packages {
		if pkg == game {
			return true
		}
		if !strings.Contains(game, "@") && strings.HasPrefix(pkg, game+"@") {
			return true
		}
	}
	return false
}

func (f *fakeIDC) peerSnapshot(exclude, game string) []RelayNode {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []RelayNode{}
	for _, node := range f.nodes {
		if exclude != "" && node.ServerID == exclude {
			continue
		}
		if game != "" && !testNodeHasGame(node, game) {
			continue
		}
		out = append(out, node)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ServerID < out[j].ServerID })
	return out
}

func (f *fakeIDC) addPackage(t *testing.T, id, name, launchExe string, files map[string]string) {
	t.Helper()
	data, hash := makeGameZip(t, files)
	f.mu.Lock()
	f.files[id] = data
	f.packages = append(f.packages, GamePackage{
		ID: id, Code: "GAME-" + strings.ToUpper(id), Name: name, Version: "1.0",
		Hash: hash, Size: int64(len(data)), Launch: LaunchConfig{Exe: launchExe},
	})
	f.mu.Unlock()
}

func (f *fakeIDC) relayedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.relayed
}

func (f *fakeIDC) announceNodeForTest(serverID, addr string, packages []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodes[serverID] = RelayNode{ServerID: serverID, Addr: addr, Packages: packages}
}

func writeTestJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// startNode creates a layer3 node whose Handler is served on an httptest server,
// so its announce address is reachable by its peers.
func startNode(t *testing.T, idc *fakeIDC, serverID, dataDir string) (*Service, *Store) {
	t.Helper()
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	store := openTestStore(t)
	svc, err := New(Config{
		ServerID: serverID, Secret: "netbar-secret", Version: "test",
		IDCURL: idc.server.URL, PeerAddr: strings.TrimPrefix(srv.URL, "http://"), PeerURL: srv.URL,
		DataDir: dataDir, ChunkSize: 4, Poll: time.Hour, Store: store,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler = svc.Handler()
	return svc, store
}

func readLaunch(t *testing.T, dir string) LaunchConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "launch.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lc LaunchConfig
	if err := json.Unmarshal(data, &lc); err != nil {
		t.Fatal(err)
	}
	return lc
}

// TestRelayP2PFlow verifies the three-layer P2P flow with IDC as the relay server:
// node A downloads from IDC and announces its package; node B has no direct peers
// and downloads every chunk through the IDC relay from node A.
func TestRelayP2PFlow(t *testing.T) {
	idc := newFakeIDC(t)
	zipData, _ := makeGameZip(t, map[string]string{
		"minesweeper.exe":  "exe-payload-1234567890",
		"minesweeper.json": `{"rows":9,"cols":9,"mines":10}`,
	})
	_ = zipData
	idc.addPackage(t, "minesweeper", "扫雷", "minesweeper.exe", map[string]string{
		"minesweeper.exe":  "exe-payload-1234567890",
		"minesweeper.json": `{"rows":9,"cols":9,"mines":10}`,
	})
	wantHash := idc.packages[0].Hash
	wantChunks := int((idc.packages[0].Size + 3) / 4)

	// Node A: downloads from IDC.
	nodeA, storeA := startNode(t, idc, "layer3-01", t.TempDir())
	if err := nodeA.PollOnce(); err != nil {
		t.Fatalf("node A PollOnce: %v", err)
	}
	progA, err := storeA.GetProgress("minesweeper")
	if err != nil {
		t.Fatal(err)
	}
	if progA.Status != "done" || progA.Source != "idc" || progA.ChunkDone != wantChunks || progA.Percent != 100 {
		t.Fatalf("node A progress = %+v, want done/idc/%d chunks", progA, wantChunks)
	}
	statusA := nodeA.Status()
	if statusA.DownloadsFrom["idc"] != wantChunks {
		t.Fatalf("node A downloads_from = %+v, want idc=%d", statusA.DownloadsFrom, wantChunks)
	}
	if len(statusA.RelayAnnounced) != 1 || statusA.RelayAnnounced[0] != "minesweeper@"+wantHash {
		t.Fatalf("node A relay announced = %+v", statusA.RelayAnnounced)
	}
	launchA := readLaunch(t, progA.InstallDir)
	if launchA.Exe != "minesweeper.exe" {
		t.Fatalf("node A launch exe = %q", launchA.Exe)
	}
	if _, err := os.Stat(filepath.Join(progA.InstallDir, "minesweeper.json")); err != nil {
		t.Fatalf("node A extracted config missing: %v", err)
	}
	peers := idc.peerSnapshot("", "")
	if len(peers) != 1 || peers[0].ServerID != "layer3-01" || peers[0].Addr != nodeA.cfg.PeerURL {
		t.Fatalf("IDC relay directory after A = %+v", peers)
	}

	// Node B: no direct peers; P2P happens through the IDC relay.
	relayedBefore := idc.relayedCount()
	nodeB, storeB := startNode(t, idc, "layer3-02", t.TempDir())
	if err := nodeB.PollOnce(); err != nil {
		t.Fatalf("node B PollOnce: %v", err)
	}
	progB, err := storeB.GetProgress("minesweeper")
	if err != nil {
		t.Fatal(err)
	}
	if progB.Status != "done" || progB.Source != "relay" || progB.ChunkDone != wantChunks || progB.Percent != 100 {
		t.Fatalf("node B progress = %+v, want done/relay/%d chunks", progB, wantChunks)
	}
	statusB := nodeB.Status()
	if statusB.DownloadsFrom["relay"] != wantChunks || statusB.DownloadsFrom["idc"] != 0 || statusB.DownloadsFrom["peer"] != 0 {
		t.Fatalf("node B downloads_from = %+v, want only relay=%d", statusB.DownloadsFrom, wantChunks)
	}
	if statusB.RelayPeers != 1 {
		t.Fatalf("node B relay_peers = %d, want 1", statusB.RelayPeers)
	}
	if idc.relayedCount()-relayedBefore != wantChunks {
		t.Fatalf("IDC relayed = %d, want %d", idc.relayedCount()-relayedBefore, wantChunks)
	}
	if got := readLaunch(t, progB.InstallDir).Exe; got != "minesweeper.exe" {
		t.Fatalf("node B launch exe = %q", got)
	}
	if !storeB.Installed("minesweeper", wantHash) {
		t.Fatal("node B should mark package installed")
	}
	// B also announced the package after syncing.
	peers = idc.peerSnapshot("", "minesweeper@"+wantHash)
	if len(peers) != 2 {
		t.Fatalf("IDC relay directory after B = %+v, want 2 nodes", peers)
	}
}

// TestRelayFallbackToIDC verifies that when the relay peer fails, chunks fall back to IDC Range.
func TestRelayFallbackToIDC(t *testing.T) {
	idc := newFakeIDC(t)
	idc.addPackage(t, "game-fb", "Fallback", "game.exe", map[string]string{
		"game.exe": "payload-for-fallback-0123456789",
	})
	hash := idc.packages[0].Hash
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "peer down", http.StatusInternalServerError)
	}))
	defer failing.Close()
	idc.announceNodeForTest("layer3-dead", failing.URL, []string{"game-fb@" + hash})

	node, store := startNode(t, idc, "layer3-03", t.TempDir())
	if err := node.PollOnce(); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	prog, err := store.GetProgress("game-fb")
	if err != nil {
		t.Fatal(err)
	}
	if prog.Status != "done" || prog.Source != "idc" {
		t.Fatalf("fallback progress = %+v, want done/idc", prog)
	}
	status := node.Status()
	if status.DownloadsFrom["idc"] == 0 || status.DownloadsFrom["relay"] != 0 {
		t.Fatalf("fallback downloads_from = %+v, want idc only", status.DownloadsFrom)
	}
	if idc.relayedCount() != 0 {
		t.Fatalf("relayed = %d, want 0 (failed relay must not count)", idc.relayedCount())
	}
	if prog.ChunkDone != int((prog.BytesTotal+3)/4) {
		t.Fatalf("chunk_done = %d, total bytes = %d", prog.ChunkDone, prog.BytesTotal)
	}
}
