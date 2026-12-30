package taskqueue

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"netbar-common/db"
)

func newTestQueue(t *testing.T, opts Options) *Queue {
	t.Helper()
	st, err := db.OpenStore(filepath.Join(t.TempDir(), "queue.db"), "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	q, err := New(st, opts)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestEnqueueRunOnceAndStats(t *testing.T) {
	q := newTestQueue(t, Options{MaxAttempts: 3})
	var got string
	q.Register("demo", func(ctx context.Context, payload string) error {
		got = payload
		return nil
	})
	job, err := q.Enqueue(context.Background(), "demo", map[string]any{"x": 1}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if job.ID == "" || job.Status != "pending" {
		t.Fatalf("unexpected job: %+v", job)
	}
	n, err := q.RunOnce(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if got != `{"x":1}` {
		t.Fatalf("payload = %q", got)
	}
	stats, err := q.Stats()
	if err != nil || stats["done"] != 1 || stats["pending"] != 0 {
		t.Fatalf("stats = %+v err=%v", stats, err)
	}
	// 已完成的不会再次执行
	if n, _ := q.RunOnce(context.Background()); n != 0 {
		t.Fatalf("done job ran again: %d", n)
	}
}

func TestRetryBackoffAndDeadLetter(t *testing.T) {
	q := newTestQueue(t, Options{MaxAttempts: 2})
	now := time.Now().UTC()
	q.nowFn = func() time.Time { return now }
	q.Register("flaky", func(ctx context.Context, payload string) error {
		return errors.New("boom")
	})
	if _, err := q.Enqueue(context.Background(), "flaky", "x", time.Time{}, 0); err != nil {
		t.Fatal(err)
	}
	if n, err := q.RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("first run = %d, %v", n, err)
	}
	stats, _ := q.Stats()
	if stats["pending"] != 1 || stats["dead"] != 0 {
		t.Fatalf("after first failure: %+v", stats)
	}
	// 未到退避时间不会重跑
	if n, _ := q.RunOnce(context.Background()); n != 0 {
		t.Fatalf("should not run before backoff: %d", n)
	}
	now = now.Add(time.Minute)
	if n, err := q.RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("second run = %d, %v", n, err)
	}
	stats, _ = q.Stats()
	if stats["dead"] != 1 {
		t.Fatalf("expected dead job: %+v", stats)
	}
}

func TestDelayedJobAndMissingHandler(t *testing.T) {
	q := newTestQueue(t, Options{MaxAttempts: 1})
	if _, err := q.Enqueue(context.Background(), "unknown", "p", time.Now().Add(time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	if n, _ := q.RunOnce(context.Background()); n != 0 {
		t.Fatalf("future job should not run: %d", n)
	}
	q.nowFn = func() time.Time { return time.Now().UTC().Add(2 * time.Hour) }
	if n, err := q.RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	stats, _ := q.Stats()
	if stats["dead"] != 1 {
		t.Fatalf("missing handler should dead-letter: %+v", stats)
	}
}

func TestStartWorkers(t *testing.T) {
	q := newTestQueue(t, Options{Poll: 20 * time.Millisecond, Workers: 2})
	done := make(chan struct{}, 1)
	q.Register("ping", func(ctx context.Context, payload string) error {
		select {
		case done <- struct{}{}:
		default:
		}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)
	if _, err := q.Enqueue(ctx, "ping", "x", time.Time{}, 0); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not process job")
	}
}
