package httpx

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSSEBrokerPublishSubscribe(t *testing.T) {
	b := NewSSEBroker(2)
	ch, cancel := b.Subscribe("events")
	if b.Subscribers("events") != 1 {
		t.Fatalf("subscribers = %d", b.Subscribers("events"))
	}
	b.Publish("events", "command", map[string]any{"machine_id": "A01", "action": "lock"})
	select {
	case ev := <-ch:
		if ev.Event != "command" || !strings.Contains(string(ev.Data), `"A01"`) {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event received")
	}
	// 缓冲区满时丢弃而不阻塞发布者
	for i := 0; i < 10; i++ {
		b.Publish("events", "flood", i)
	}
	cancel()
	if b.Subscribers("events") != 0 {
		t.Fatalf("subscribers after cancel = %d", b.Subscribers("events"))
	}
}

func TestSSEHandlerStreaming(t *testing.T) {
	b := NewSSEBroker(4)
	// 经 Wrap 包装后仍必须支持 Flusher，否则 SSE 连接会退化为 500。
	srv := httptest.NewServer(Wrap("portal-ui", b.Handle("events", 20*time.Millisecond)))
	defer srv.Close()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		b.Publish("events", "command", map[string]any{"id": "c1"})
	}()
	sc := bufio.NewScanner(resp.Body)
	var gotData, gotEvent, gotComment bool
	deadline := time.Now().Add(2 * time.Second)
	for sc.Scan() && time.Now().Before(deadline) {
		line := sc.Text()
		switch {
		case line == ": ping":
			gotComment = true
		case line == "event: command":
			gotEvent = true
		case strings.HasPrefix(line, "data: "):
			gotData = true
		}
		if gotData && gotEvent {
			break
		}
	}
	if !gotData || !gotEvent {
		t.Fatalf("stream missing event: event=%v data=%v", gotEvent, gotData)
	}
	_ = gotComment
}
