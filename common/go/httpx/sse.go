package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// SSEEvent 是推送给订阅者的一条事件。
type SSEEvent struct {
	ID    string
	Event string
	Data  []byte
}

// SSEBroker 是进程内主题广播器：发布者按主题 Publish，SSE 连接按主题订阅。
type SSEBroker struct {
	mu     sync.Mutex
	topics map[string]map[chan SSEEvent]struct{}
	buf    int
}

// NewSSEBroker 创建带订阅者缓冲的广播器；buf <= 0 时默认 16。
func NewSSEBroker(buf int) *SSEBroker {
	if buf <= 0 {
		buf = 16
	}
	return &SSEBroker{topics: map[string]map[chan SSEEvent]struct{}{}, buf: buf}
}

// Subscribe 订阅主题，返回事件通道与取消函数；取消后通道不再接收事件。
func (b *SSEBroker) Subscribe(topic string) (<-chan SSEEvent, func()) {
	ch := make(chan SSEEvent, b.buf)
	b.mu.Lock()
	if b.topics[topic] == nil {
		b.topics[topic] = map[chan SSEEvent]struct{}{}
	}
	b.topics[topic][ch] = struct{}{}
	b.mu.Unlock()
	cancel := func() {
		b.mu.Lock()
		if subs := b.topics[topic]; subs != nil {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(b.topics, topic)
			}
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish 将 v 序列化为 JSON 后广播给主题订阅者；订阅者缓冲区满时丢弃该事件，避免阻塞业务请求。
func (b *SSEBroker) Publish(topic, event string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	ev := SSEEvent{ID: fmt.Sprintf("%d", time.Now().UnixNano()), Event: event, Data: raw}
	b.mu.Lock()
	for ch := range b.topics[topic] {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.Unlock()
}

// Subscribers 返回主题当前订阅者数量（用于观测与测试）。
func (b *SSEBroker) Subscribers(topic string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.topics[topic])
}

// Handle 返回 SSE HTTP 处理器：以 text/event-stream 持续推送主题事件，并按 heartbeat 发送注释心跳。
func (b *SSEBroker) Handle(topic string, heartbeat time.Duration) http.HandlerFunc {
	if heartbeat <= 0 {
		heartbeat = 15 * time.Second
	}
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "streaming unsupported"})
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/event-stream; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("Connection", "keep-alive")
		h.Set("X-Accel-Buffering", "no")

		events, cancel := b.Subscribe(topic)
		defer cancel()
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		hb := time.NewTicker(heartbeat)
		defer hb.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case ev := <-events:
				if ev.ID != "" {
					_, _ = fmt.Fprintf(w, "id: %s\n", ev.ID)
				}
				if ev.Event != "" {
					_, _ = fmt.Fprintf(w, "event: %s\n", ev.Event)
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", ev.Data)
				flusher.Flush()
			case <-hb.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			}
		}
	}
}
