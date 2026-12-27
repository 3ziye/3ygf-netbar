package agent

import (
	"bytes"
	"context"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"netbar-common/iscsi"
	"netbar-common/iscsi/iscsitest"
)

func startLocalISCSITarget(t *testing.T, ag *Agent) (addr string, stop func()) {
	t.Helper()
	target := iscsi.NewServer(iscsi.Config{
		IQN: "iqn.2024-01.netbar:c-diskless",
		Logf: func(string, ...any) {},
		Open: func(string) (iscsi.Backend, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := ag.EnsureMounted(ctx); err != nil {
				return nil, err
			}
			return ag.BlockBackend(), nil
		},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = target.Serve(ctx, ln)
		close(done)
	}()
	return ln.Addr().String(), func() {
		cancel()
		<-done
	}
}

func TestLocalISCSIBlockBackend(t *testing.T) {
	chunkSize := int64(64 << 10)
	fake := newFakeDiskless(chunkSize, 4) // 256 KiB image, chunks A/B/C/D
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	ag := New(Config{
		Diskless:      srv.URL,
		MachineID:     "LOCAL-01",
		Image:         "img",
		CacheMB:       4,
		FlushInterval: time.Hour, // buffered writes until SYNCHRONIZE CACHE
		RetryCount:    1,
		RetryInterval: 10 * time.Millisecond,
		RequestTimeout: 2 * time.Second,
		ISCSIAddr:     "127.0.0.1:0",
		ISCSIIQN:      "iqn.2024-01.netbar:c-diskless",
	})
	addr, stopTarget := startLocalISCSITarget(t, ag)
	defer stopTarget()

	cl, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.1991-05.com.microsoft:local-pc",
		TargetName:    "iqn.2024-01.netbar:c-diskless",
	})
	if err != nil {
		t.Fatalf("dial local target: %v", err)
	}
	defer cl.Close()

	if _, err := cl.Inquiry(); err != nil {
		t.Fatalf("inquiry: %v", err)
	}
	last, bs, err := cl.ReadCapacity10()
	if err != nil || bs != 512 || last != uint32(256<<10/512-1) {
		t.Fatalf("capacity last=%d bs=%d err=%v", last, bs, err)
	}

	// Base chunk 0 is all 'A' (0x41): read first two sectors.
	got, err := cl.Read10(0, 2)
	if err != nil {
		t.Fatalf("read base: %v", err)
	}
	if !bytes.Equal(got, bytes.Repeat([]byte{'A'}, 1024)) {
		t.Fatalf("base read mismatch")
	}

	// Write sector 4 (offset 2048) through the local iSCSI target.
	pattern := bytes.Repeat([]byte{0x5A}, 512)
	if err := cl.Write10(4, pattern, false); err != nil {
		t.Fatalf("write via iSCSI: %v", err)
	}
	readBack, err := cl.Read10(3, 3)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !bytes.Equal(readBack[512:1024], pattern) {
		t.Fatalf("written sector mismatch")
	}
	if !bytes.Equal(readBack[0:512], bytes.Repeat([]byte{'A'}, 512)) ||
		!bytes.Equal(readBack[1024:], bytes.Repeat([]byte{'A'}, 512)) {
		t.Fatalf("neighboring sectors were not preserved by read-modify-write")
	}

	// SYNCHRONIZE CACHE flushes the buffered diff chunk to disklessd.
	if err := cl.SyncCache(); err != nil {
		t.Fatalf("sync cache: %v", err)
	}
	fake.mu.Lock()
	var sid string
	for id := range fake.sessions {
		sid = id
	}
	diff := fake.sessions[sid].diff[0]
	fake.mu.Unlock()
	if int64(len(diff)) != chunkSize {
		t.Fatalf("flushed diff chunk len=%d, want %d", len(diff), chunkSize)
	}
	if !bytes.Equal(diff[2048:2560], pattern) || !bytes.Equal(diff[0:512], bytes.Repeat([]byte{'A'}, 512)) {
		t.Fatalf("flushed diff chunk content wrong")
	}

	// RESET clears the fake diff, then iSCSI reads fall back to the base image.
	if err := ag.Reset(context.Background()); err != nil {
		t.Fatalf("reset: %v", err)
	}
	afterReset, err := cl.Read10(4, 1)
	if err != nil {
		t.Fatalf("read after reset: %v", err)
	}
	if !bytes.Equal(afterReset, bytes.Repeat([]byte{'A'}, 512)) {
		t.Fatalf("read after reset did not fall back to base")
	}

	if err := cl.Logout(); err != nil {
		t.Fatalf("logout: %v", err)
	}
}

func TestLocalISCSITargetUnavailableWhenAuthDenied(t *testing.T) {
	fake := newFakeDiskless(64<<10, 2)
	fake.authDeny = true
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	ag := New(Config{
		Diskless:       srv.URL,
		MachineID:      "DENIED-01",
		Image:          "img",
		RetryCount:     0,
		RetryInterval:  10 * time.Millisecond,
		RequestTimeout: 2 * time.Second,
	})
	addr, stop := startLocalISCSITarget(t, ag)
	defer stop()
	if _, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.1991-05.com.microsoft:local-pc",
		TargetName:    "iqn.2024-01.netbar:c-diskless",
	}); err == nil {
		t.Fatalf("expected iSCSI login rejection when disklessd auth denies mount")
	}
}

func TestStatusReportsISCSIInfo(t *testing.T) {
	ag := New(Config{ISCSIAddr: "127.0.0.1:3260", ISCSIIQN: "iqn.2024-01.netbar:c-diskless", Version: "0.2.0"})
	st := ag.Status()
	if st.ISCSIAddr != "127.0.0.1:3260" || st.ISCSIIQN != "iqn.2024-01.netbar:c-diskless" {
		t.Fatalf("status iscsi fields = %q/%q", st.ISCSIAddr, st.ISCSIIQN)
	}
}
