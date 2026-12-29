package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"netbar-common/httpclient"
	"netbar-common/httpx"
)

// RelayNode is a layer3 store node registered as a P2P source on the IDC relay.
type RelayNode struct {
	ServerID  string   `json:"server_id"`
	Addr      string   `json:"addr"`
	Packages  []string `json:"packages"` // fully owned packages: id@hash
	UpdatedAt string   `json:"updated_at"`
}

// relayRegistry keeps the in-memory P2P relay directory and counters on IDC.
// The relay lets store nodes exchange cached game chunks through IDC (the relay
// server) without requiring direct reachability between stores.
type relayRegistry struct {
	mu          sync.RWMutex
	nodes       map[string]RelayNode
	relayed     int64
	byNode      map[string]int64
	lastRelayAt string
}

func newRelayRegistry() *relayRegistry {
	return &relayRegistry{nodes: map[string]RelayNode{}, byNode: map[string]int64{}}
}

var relayReg = newRelayRegistry()

// announce registers/updates one node's package list.
func (r *relayRegistry) announce(node RelayNode) {
	node.Addr = strings.TrimRight(node.Addr, "/")
	seen := map[string]bool{}
	clean := make([]string, 0, len(node.Packages))
	for _, pkg := range node.Packages {
		pkg = strings.TrimSpace(pkg)
		if pkg != "" && !seen[pkg] {
			seen[pkg] = true
			clean = append(clean, pkg)
		}
	}
	node.Packages = clean
	node.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	r.mu.Lock()
	r.nodes[node.ServerID] = node
	r.mu.Unlock()
}

// peers returns registered nodes (optionally filtered by package tag, excluding one server).
func (r *relayRegistry) peers(exclude, game string) []RelayNode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]RelayNode, 0, len(r.nodes))
	for _, node := range r.nodes {
		if exclude != "" && node.ServerID == exclude {
			continue
		}
		if game != "" && !nodeHasGame(node, game) {
			continue
		}
		out = append(out, node)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ServerID < out[j].ServerID })
	return out
}

// candidates returns nodes owning the package tag, excluding the requester, as relay targets.
func (r *relayRegistry) candidates(tag, exclude string) []RelayNode {
	return r.peers(exclude, tag)
}

func nodeHasGame(node RelayNode, game string) bool {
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

func (r *relayRegistry) recordRelay(nodeID string) {
	r.mu.Lock()
	r.relayed++
	r.byNode[nodeID]++
	r.lastRelayAt = time.Now().UTC().Format(time.RFC3339)
	r.mu.Unlock()
}

func (r *relayRegistry) nodeCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.nodes)
}

// handleRelayAnnounce: POST /api/server/relay/announce (X-Server-Token).
// Body: {"server_id":"layer3-01","addr":"http://127.0.0.1:22004","packages":["id@hash"]}
func handleRelayAnnounce(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "read body failed"})
		return
	}
	var node RelayNode
	if err := json.Unmarshal(body, &node); err != nil || node.ServerID == "" || node.Addr == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "server_id、addr 必填"})
		return
	}
	if !strings.HasPrefix(node.Addr, "http://") && !strings.HasPrefix(node.Addr, "https://") {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "addr 必须是 http(s):// 地址"})
		return
	}
	if !st.ServerTokenValid(node.ServerID, r.Header.Get("X-Server-Token")) {
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "服务端 token 无效"})
		return
	}
	relayReg.announce(node)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "nodes": relayReg.nodeCount()})
}

// handleRelayPeers: GET /api/server/relay/peers?exclude=<server_id>&game=<id|id@hash>
func handleRelayPeers(w http.ResponseWriter, r *http.Request) {
	peers := relayReg.peers(strings.TrimSpace(r.URL.Query().Get("exclude")), strings.TrimSpace(r.URL.Query().Get("game")))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "peers": peers})
}

// handleRelayPiece: GET /api/server/relay/piece/{gameID}/{idx}?chunk=N&hash=...&exclude=<server_id>
// IDC (as the P2P relay server) proxies the chunk request to a registered node that owns
// the package, so store nodes never need direct connectivity to each other.
func handleRelayPiece(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil || idx < 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "bad idx"})
		return
	}
	chunk := int64(4 << 20)
	if q := r.URL.Query().Get("chunk"); q != "" {
		if n, e := strconv.ParseInt(q, 10, 64); e == nil && n > 0 {
			chunk = n
		}
	}
	hash := strings.TrimSpace(r.URL.Query().Get("hash"))
	exclude := strings.TrimSpace(r.URL.Query().Get("exclude"))
	tag := gameID
	if hash != "" {
		tag = gameID + "@" + hash
	}
	candidates := relayReg.candidates(tag, exclude)
	if len(candidates) == 0 {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "no relay peer"})
		return
	}
	client := httpclient.NoProxy(30 * time.Second)
	lastErr := ""
	for i, node := range candidates {
		if i >= 3 {
			break
		}
		target := node.Addr + "/api/piece/" + url.PathEscape(gameID) + "/" + strconv.Itoa(idx) +
			"?chunk=" + strconv.FormatInt(chunk, 10)
		resp, err := client.Get(target)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			lastErr = "peer " + node.ServerID + " HTTP " + strconv.Itoa(resp.StatusCode) + ": " + strings.TrimSpace(string(body))
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, chunk+1))
		resp.Body.Close()
		if err != nil {
			lastErr = err.Error()
			continue
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("X-Relay-Node", node.ServerID)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		relayReg.recordRelay(node.ServerID)
		return
	}
	httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "relay failed: " + lastErr})
}

// handleRelayStatus: GET /api/server/relay/status
func handleRelayStatus(w http.ResponseWriter, r *http.Request) {
	relayReg.mu.RLock()
	nodes := make([]RelayNode, 0, len(relayReg.nodes))
	for _, n := range relayReg.nodes {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ServerID < nodes[j].ServerID })
	byNode := make(map[string]int64, len(relayReg.byNode))
	for k, v := range relayReg.byNode {
		byNode[k] = v
	}
	relayed := relayReg.relayed
	last := relayReg.lastRelayAt
	relayReg.mu.RUnlock()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok": true, "role": "relay", "server": "idc",
		"nodes": nodes, "relayed_total": relayed, "by_node": byNode, "last_relay_at": last,
	})
}
