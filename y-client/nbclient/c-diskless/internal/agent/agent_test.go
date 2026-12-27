package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSession struct {
	id        string
	machineID string
	image     string
	diff      map[int64][]byte
}

type fakeDiskless struct {
	mu        sync.Mutex
	chunkSize int64
	base      [][]byte
	sessions  map[string]*fakeSession
	nextID    int
	authDeny  bool
	failReads int
	reads     int
	writes    int
	diffPosts map[int64]int
}

func newFakeDiskless(chunkSize int64, chunks int) *fakeDiskless {
	f := &fakeDiskless{
		chunkSize: chunkSize,
		sessions:  map[string]*fakeSession{},
		diffPosts: map[int64]int{},
	}
	for i := 0; i < chunks; i++ {
		chunk := bytes.Repeat([]byte{byte('A' + i)}, int(chunkSize))
		f.base = append(f.base, chunk)
	}
	return f
}

func (f *fakeDiskless) imageSize() int64 { return f.chunkSize * int64(len(f.base)) }

func (f *fakeDiskless) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPost && path == "/api/session":
			if f.authDeny {
				writeTestJSON(w, http.StatusForbidden, map[string]any{"error": "机位未授权"})
				return
			}
			var in struct {
				MachineID string `json:"machine_id"`
				Image     string `json:"image"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in.MachineID == "" {
				writeTestJSON(w, http.StatusForbidden, map[string]any{"error": "machine_id 必填"})
				return
			}
			if in.Image == "" {
				in.Image = "img"
			}
			for _, s := range f.sessions {
				if s.machineID == in.MachineID && s.image == in.Image {
					writeTestJSON(w, http.StatusOK, map[string]any{"ok": true, "chunk_size": f.chunkSize, "session": f.sessionView(s)})
					return
				}
			}
			f.nextID++
			s := &fakeSession{id: fmt.Sprintf("sid-%04d", f.nextID), machineID: in.MachineID, image: in.Image, diff: map[int64][]byte{}}
			f.sessions[s.id] = s
			writeTestJSON(w, http.StatusOK, map[string]any{"ok": true, "chunk_size": f.chunkSize, "session": f.sessionView(s)})
		case strings.HasPrefix(path, "/api/session/"):
			rest := strings.TrimPrefix(path, "/api/session/")
			parts := strings.Split(rest, "/")
			sid := parts[0]
			s, ok := f.sessions[sid]
			if !ok {
				writeTestJSON(w, http.StatusNotFound, map[string]any{"error": "会话不存在"})
				return
			}
			if len(parts) == 1 && r.Method == http.MethodDelete {
				delete(f.sessions, sid)
				writeTestJSON(w, http.StatusOK, map[string]any{"ok": true})
				return
			}
			if len(parts) == 2 && parts[1] == "reset" && r.Method == http.MethodPost {
				s.diff = map[int64][]byte{}
				writeTestJSON(w, http.StatusOK, map[string]any{"ok": true})
				return
			}
			if len(parts) == 3 && parts[1] == "chunk" {
				idx, _ := strconv.ParseInt(parts[2], 10, 64)
				switch r.Method {
				case http.MethodGet:
					if f.failReads > 0 {
						f.failReads--
						writeTestJSON(w, http.StatusInternalServerError, map[string]any{"error": "临时故障"})
						return
					}
					f.reads++
					if data, ok := s.diff[idx]; ok {
						w.Header().Set("Content-Type", "application/octet-stream")
						_, _ = w.Write(data)
						return
					}
					if idx >= 0 && int(idx) < len(f.base) {
						w.Header().Set("Content-Type", "application/octet-stream")
						_, _ = w.Write(f.base[idx])
						return
					}
					w.WriteHeader(http.StatusOK)
				case http.MethodPost:
					data, _ := io.ReadAll(r.Body)
					if len(data) == 0 || int64(len(data)) > f.chunkSize {
						writeTestJSON(w, http.StatusBadRequest, map[string]any{"error": "bad body"})
						return
					}
					f.writes++
					f.diffPosts[idx]++
					s.diff[idx] = data
					writeTestJSON(w, http.StatusOK, map[string]any{"ok": true, "idx": idx})
				}
				return
			}
			writeTestJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
		default:
			writeTestJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
		}
	})
}

func (f *fakeDiskless) sessionView(s *fakeSession) map[string]any {
	return map[string]any{
		"id": s.id, "machine_id": s.machineID, "image": s.image,
		"image_size": f.imageSize(), "chunk_size": f.chunkSize, "created_at": "2026-01-01T00:00:00Z",
	}
}

func writeTestJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func startFake(t *testing.T, chunkSize int64, chunks int) (*fakeDiskless, *httptest.Server) {
	t.Helper()
	fake := newFakeDiskless(chunkSize, chunks)
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	return fake, srv
}

func testAgent(url string) *Agent {
	return New(Config{
		Diskless: url, MachineID: "M01", Image: "img",
		CacheMB: 1, FlushInterval: 0, RetryCount: 0, RetryInterval: time.Millisecond, RequestTimeout: 2 * time.Second,
	})
}

func TestMountReadWriteResetUnmount(t *testing.T) {
	fake, srv := startFake(t, 64, 2)
	a := testAgent(srv.URL)
	ctx := context.Background()

	sess, err := a.Mount(ctx, "", "")
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	if sess.ID == "" || sess.ChunkSize != 64 || sess.ImageSize != 128 {
		t.Fatalf("unexpected session: %+v", sess)
	}
	base, err := a.ReadChunk(ctx, 0)
	if err != nil {
		t.Fatalf("read base: %v", err)
	}
	if !bytes.Equal(base, bytes.Repeat([]byte("A"), 64)) {
		t.Fatalf("unexpected base chunk: %q", base)
	}

	diff := bytes.Repeat([]byte("Z"), 64)
	if err := a.WriteChunk(ctx, 0, diff); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := fake.sessions[sess.ID].diff[0]; !bytes.Equal(got, diff) {
		t.Fatalf("server diff mismatch: %q", got)
	}
	if got, err := a.ReadChunk(ctx, 0); err != nil || !bytes.Equal(got, diff) {
		t.Fatalf("read cached diff: %q err=%v", got, err)
	}

	if err := a.Reset(ctx); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if len(fake.sessions[sess.ID].diff) != 0 {
		t.Fatalf("server diff not cleared: %v", fake.sessions[sess.ID].diff)
	}
	if got, err := a.ReadChunk(ctx, 0); err != nil || !bytes.Equal(got, bytes.Repeat([]byte("A"), 64)) {
		t.Fatalf("read after reset: %q err=%v", got, err)
	}

	if err := a.Unmount(ctx); err != nil {
		t.Fatalf("unmount: %v", err)
	}
	if st := a.Status(); st.Mounted {
		t.Fatalf("still mounted after unmount")
	}
	if _, ok := fake.sessions[sess.ID]; ok {
		t.Fatalf("session still on server after unmount")
	}
}

func TestMountReusesSessionAndSwitchCleansOld(t *testing.T) {
	fake, srv := startFake(t, 64, 2)
	a := testAgent(srv.URL)
	ctx := context.Background()
	s1, err := a.Mount(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := a.Mount(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if s1.ID != s2.ID {
		t.Fatalf("expected session reuse: %s vs %s", s1.ID, s2.ID)
	}
	s3, err := a.Mount(ctx, "M02", "")
	if err != nil {
		t.Fatal(err)
	}
	if s3.ID == s1.ID || s3.MachineID != "M02" {
		t.Fatalf("expected new session for other machine: %+v", s3)
	}
	if _, ok := fake.sessions[s1.ID]; ok {
		t.Fatalf("old session %s should be dropped after switching", s1.ID)
	}
}

func TestMountForbidden(t *testing.T) {
	fake, srv := startFake(t, 64, 1)
	fake.authDeny = true
	a := testAgent(srv.URL)
	_, err := a.Mount(context.Background(), "", "")
	ce, ok := err.(*ClientError)
	if !ok || ce.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ClientError, got %v", err)
	}
}

func TestCacheHitAndEviction(t *testing.T) {
	_, srv := startFake(t, 300*1024, 4)
	a := New(Config{
		Diskless: srv.URL, MachineID: "M01", Image: "img", CacheMB: 1,
		RetryInterval: time.Millisecond, RequestTimeout: 2 * time.Second,
	})
	ctx := context.Background()
	if _, err := a.Mount(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	for idx := int64(0); idx < 4; idx++ {
		if _, err := a.ReadChunk(ctx, idx); err != nil {
			t.Fatalf("read %d: %v", idx, err)
		}
	}
	st := a.Status()
	if st.Stats.CacheHits != 0 || st.Stats.CacheMisses != 4 {
		t.Fatalf("unexpected hit stats: %+v", st.Stats)
	}
	// All 1.2MB cannot fit in 1MB, so chunk 0 was evicted.
	if _, err := a.ReadChunk(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if st := a.Status(); st.Stats.CacheMisses != 5 || st.CacheBytes > 1<<20 {
		t.Fatalf("expected eviction and cache miss: %+v bytes=%d", st.Stats, st.CacheBytes)
	}
	// Chunk 2 is still cached (chunk 1 was the LRU victim).
	if _, err := a.ReadChunk(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if st := a.Status(); st.Stats.CacheHits != 1 {
		t.Fatalf("expected cache hit, stats: %+v", st.Stats)
	}
}

func TestAsyncWriteCoalescingAndFlush(t *testing.T) {
	fake, srv := startFake(t, 64, 2)
	a := New(Config{
		Diskless: srv.URL, MachineID: "M01", Image: "img", CacheMB: 1,
		FlushInterval: time.Hour, RetryInterval: time.Millisecond, RequestTimeout: 2 * time.Second,
	})
	ctx := context.Background()
	if _, err := a.Mount(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteChunk(ctx, 1, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteChunk(ctx, 1, []byte("second")); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteChunk(ctx, 0, []byte("other")); err != nil {
		t.Fatal(err)
	}
	if st := a.Status(); st.PendingChunks != 2 {
		t.Fatalf("expected 2 pending chunks, got %d", st.PendingChunks)
	}
	if got, err := a.ReadChunk(ctx, 1); err != nil || string(got) != "second" {
		t.Fatalf("pending read: %q err=%v", got, err)
	}
	if fake.writes != 0 {
		t.Fatalf("async writes should not post immediately, got %d", fake.writes)
	}
	n, err := a.Flush(ctx)
	if err != nil || n != 2 {
		t.Fatalf("flush: n=%d err=%v", n, err)
	}
	if fake.diffPosts[1] != 1 {
		t.Fatalf("expected coalesced single post for idx 1, got %d", fake.diffPosts[1])
	}
	if string(fake.sessions[a.Status().Session.ID].diff[1]) != "second" {
		t.Fatalf("server diff mismatch after flush")
	}
	if st := a.Status(); st.PendingChunks != 0 || st.Stats.FlushedChunks != 2 {
		t.Fatalf("unexpected state after flush: %+v", st)
	}
	// Another flush has nothing pending.
	if n, err := a.Flush(ctx); err != nil || n != 0 {
		t.Fatalf("second flush: n=%d err=%v", n, err)
	}
}

func TestAutoRemountOnLostSessionKeepsPending(t *testing.T) {
	fake, srv := startFake(t, 64, 2)
	a := New(Config{
		Diskless: srv.URL, MachineID: "M01", Image: "img", CacheMB: 1,
		FlushInterval: time.Hour, RetryInterval: time.Millisecond, RequestTimeout: 2 * time.Second,
	})
	ctx := context.Background()
	sess, err := a.Mount(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.WriteChunk(ctx, 0, []byte("pending-diff")); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	delete(fake.sessions, sess.ID)
	fake.mu.Unlock()
	if _, err := a.Flush(ctx); err != nil {
		t.Fatalf("flush with lost session should remount: %v", err)
	}
	st := a.Status()
	if !st.Mounted || st.Session == nil || st.Session.ID == sess.ID {
		t.Fatalf("expected new session, got %+v", st.Session)
	}
	if st.Stats.Remounts != 1 {
		t.Fatalf("expected 1 remount, got %d", st.Stats.Remounts)
	}
	if string(fake.sessions[st.Session.ID].diff[0]) != "pending-diff" {
		t.Fatalf("pending write lost across remount")
	}
}

func TestReadRemountsAndRetries(t *testing.T) {
	fake, srv := startFake(t, 64, 2)
	fake.failReads = 2
	a := New(Config{
		Diskless: srv.URL, MachineID: "M01", Image: "img", CacheMB: 1,
		RetryCount: 2, RetryInterval: time.Millisecond, RequestTimeout: 2 * time.Second,
	})
	ctx := context.Background()
	sess, err := a.Mount(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := a.ReadChunk(ctx, 1)
	if err != nil {
		t.Fatalf("read after retries: %v", err)
	}
	if !bytes.Equal(data, bytes.Repeat([]byte("B"), 64)) {
		t.Fatalf("wrong base chunk: %q", data)
	}
	fake.mu.Lock()
	delete(fake.sessions, sess.ID)
	fake.mu.Unlock()
	// Chunk 1 is cached locally; read chunk 0 to hit the lost session.
	data, err = a.ReadChunk(ctx, 0)
	if err != nil || !bytes.Equal(data, bytes.Repeat([]byte("A"), 64)) {
		t.Fatalf("read after lost session: %q err=%v", data, err)
	}
	if st := a.Status(); st.Stats.Remounts != 1 || st.Session.ID == sess.ID {
		t.Fatalf("expected remount: stats=%+v session=%+v", st.Stats, st.Session)
	}
}

func TestWriteThroughValidation(t *testing.T) {
	_, srv := startFake(t, 64, 2)
	a := testAgent(srv.URL)
	ctx := context.Background()
	if _, err := a.Mount(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteChunk(ctx, 0, nil); err == nil {
		t.Fatalf("empty write should fail")
	}
	if err := a.WriteChunk(ctx, 0, bytes.Repeat([]byte("x"), 65)); err == nil {
		t.Fatalf("oversized write should fail")
	}
	if err := a.WriteChunk(ctx, 2, []byte("x")); err == nil {
		t.Fatalf("out-of-range write should fail")
	}
	_ = a.Unmount(ctx)
}

func TestLocalHTTPProxy(t *testing.T) {
	_, srv := startFake(t, 64, 2)
	a := testAgent(srv.URL)
	proxy := httptest.NewServer(a.Handler())
	defer proxy.Close()
	client := proxy.Client()

	resp, err := client.Get(proxy.URL + "/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	resp, err = client.Post(proxy.URL+"/api/mount", "application/json", strings.NewReader(`{}`))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("mount: resp=%v err=%v", resp, err)
	}
	var mountOut struct {
		OK      bool    `json:"ok"`
		Session Session `json:"session"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&mountOut)
	resp.Body.Close()
	if !mountOut.OK || mountOut.Session.ID == "" {
		t.Fatalf("bad mount response: %+v", mountOut)
	}

	resp, err = client.Post(proxy.URL+"/api/block/0", "application/octet-stream", strings.NewReader("hello-proxy"))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("write block: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	resp, err = client.Get(proxy.URL + "/api/block/0")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("read block: resp=%v err=%v", resp, err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "hello-proxy" {
		t.Fatalf("block body mismatch: %q", body)
	}

	resp, err = client.Post(proxy.URL+"/api/reset", "application/json", nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("reset: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()

	resp, err = client.Get(proxy.URL + "/api/block/bad")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad idx should be 400, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = client.Post(proxy.URL+"/api/unmount", "application/json", nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("unmount: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()
	st := a.Status()
	if st.Mounted || st.PendingChunks != 0 {
		t.Fatalf("unexpected state after unmount: %+v", st)
	}
}
