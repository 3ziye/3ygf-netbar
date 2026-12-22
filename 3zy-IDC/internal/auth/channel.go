package auth

import (
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

// ChannelMessage is one signed envelope sent from IDC to a store portal.
type ChannelMessage struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	TS      int64          `json:"ts"`
	Payload map[string]any `json:"payload"`
	Sig     string         `json:"sig"`
}

// ChannelHub holds the outbound queue per store and the in-flight reply map.
// Portal long-polls /api/server/channel to receive one message; it POSTs the
// reply to /api/server/channel/reply, which unblocks the waiting caller.
type ChannelHub struct {
	mu       sync.Mutex
	queues   map[string][]ChannelMessage  // serverID -> pending messages
	waiters  map[string]chan ChannelReply // message id -> reply channel
	seen     map[string]time.Time         // id dedup
	lastSeen map[string]time.Time         // serverID -> last long-poll
	seq      int
}

type ChannelReply struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

func NewChannelHub() *ChannelHub {
	return &ChannelHub{
		queues:   map[string][]ChannelMessage{},
		waiters:  map[string]chan ChannelReply{},
		seen:     map[string]time.Time{},
		lastSeen: map[string]time.Time{},
	}
}

// send enqueues a message and waits up to timeout for the portal's reply.
func (h *ChannelHub) send(serverID, msgType string, payload map[string]any, secret string, timeout time.Duration) (ChannelReply, bool) {
	h.mu.Lock()
	h.seq++
	id := "m-" + time.Now().Format("150405") + "-" + itoa(h.seq)
	msg := ChannelMessage{ID: id, Type: msgType, TS: time.Now().Unix(), Payload: payload}
	msg.Sig = channelSig(secret, msg)
	h.queues[serverID] = append(h.queues[serverID], msg)
	ch := make(chan ChannelReply, 1)
	h.waiters[id] = ch
	h.seen[id] = time.Now()
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.waiters, id)
		h.mu.Unlock()
	}()
	select {
	case reply := <-ch:
		return reply, true
	case <-time.After(timeout):
		return ChannelReply{OK: false, Error: "portal 响应超时"}, false
	}
}

// take returns one pending message for the server (long-poll caller).
// It also records the store as online.
func (h *ChannelHub) take(serverID string) (ChannelMessage, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastSeen[serverID] = time.Now()
	q := h.queues[serverID]
	if len(q) == 0 {
		return ChannelMessage{}, false
	}
	msg := q[0]
	h.queues[serverID] = q[1:]
	return msg, true
}

// onlineStores lists stores whose portal long-polled within window, sorted for stable output.
func (h *ChannelHub) onlineStores(window time.Duration) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().Add(-window)
	ids := make([]string, 0, len(h.lastSeen))
	for id, t := range h.lastSeen {
		if t.After(cutoff) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// StorePushResult is one store's outcome of a PushOnline broadcast.
type StorePushResult struct {
	ServerID string `json:"server_id"`
	OK       bool   `json:"ok"`
	Data     any    `json:"data,omitempty"`
	Error    string `json:"error,omitempty"`
}

// PushOnline sends msgType to every store whose portal is currently long-polling
// (seen within 60s) and waits up to timeout for all replies.
func (s *Server) PushOnline(msgType string, payload map[string]any, timeout time.Duration) []StorePushResult {
	ids := s.hub.onlineStores(60 * time.Second)
	out := make([]StorePushResult, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			secret, _ := s.storeSecret(id)
			reply, got := s.hub.send(id, msgType, payload, secret, timeout)
			out[i] = StorePushResult{ServerID: id, OK: got && reply.OK, Data: reply.Data, Error: reply.Error}
		}(i, id)
	}
	wg.Wait()
	return out
}

// reply delivers a portal's reply to the waiting sender.
func (h *ChannelHub) reply(id string, r ChannelReply) bool {
	h.mu.Lock()
	ch, ok := h.waiters[id]
	h.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case ch <- r:
		return true
	default:
		return false
	}
}

// channelSig signs id+type+ts+sha256(canonical(payload)).
func channelSig(secret string, m ChannelMessage) string {
	payload, _ := json.Marshal(m.Payload)
	body := m.ID + "\n" + m.Type + "\n" + itoa64(m.TS) + "\n" + authkit.Hash(string(payload))
	return authkit.Sign(secret, body)
}

func (s *Server) handleChannel(w http.ResponseWriter, r *http.Request) {
	serverID, ok := s.verifyStoreAuth(r)
	if !ok {
		httpx.WriteJSON(w, 401, map[string]any{"error": "门店令牌无效"})
		return
	}
	// Long-poll: up to 25s, check every 500ms.
	deadline := time.Now().Add(25 * time.Second)
	for {
		if msg, found := s.hub.take(serverID); found {
			httpx.WriteJSON(w, 200, map[string]any{"message": msg})
			return
		}
		if time.Now().After(deadline) || r.Context().Err() != nil {
			httpx.WriteJSON(w, 200, map[string]any{"message": nil})
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (s *Server) handleChannelReply(w http.ResponseWriter, r *http.Request) {
	serverID, ok := s.verifyStoreAuth(r)
	if !ok {
		httpx.WriteJSON(w, 401, map[string]any{"error": "门店令牌无效"})
		return
	}
	var req struct {
		ID    string `json:"id"`
		OK    bool   `json:"ok"`
		Data  any    `json:"data"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "id 必填"})
		return
	}
	_ = serverID // could verify the message belongs to this store
	accepted := s.hub.reply(req.ID, ChannelReply{OK: req.OK, Data: req.Data, Error: req.Error})
	httpx.WriteJSON(w, 200, map[string]any{"ok": accepted})
}

// storeSecret returns the HMAC key for a server: SHA256(raw secret).
// Configured stores (-server-secrets) hash their raw secret here; enrolled
// stores already stored SHA256(secret) as the proof. Both sides (portal + IDC)
// therefore sign with SHA256(secret) and never transmit the raw secret.
func (s *Server) storeSecret(serverID string) (string, bool) {
	if sec, ok := s.secrets[serverID]; ok && sec != "" {
		return authkit.Hash(sec), true
	}
	hash, ok, err := s.st.ServerSecretHash(serverID)
	if err == nil && ok && hash != "" {
		return hash, true
	}
	return "", false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := [20]byte{}
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func itoa64(n int64) string { return itoa(int(n)) }
