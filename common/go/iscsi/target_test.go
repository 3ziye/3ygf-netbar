package iscsi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"netbar-common/iscsi/iscsitest"
)

type memBackend struct {
	mu     sync.Mutex
	data   []byte
	syncs  int
	closed bool
}

func newMemBackend(size int) *memBackend {
	return &memBackend{data: make([]byte, size)}
}

func (m *memBackend) Size() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.data))
}

func (m *memBackend) ReadAt(p []byte, off int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if off < 0 || off >= int64(len(m.data)) {
		return 0, io.EOF
	}
	n := copy(p, m.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (m *memBackend) WriteAt(p []byte, off int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if off < 0 || off+int64(len(p)) > int64(len(m.data)) {
		return 0, errors.New("out of range")
	}
	return copy(m.data[off:], p), nil
}

func (m *memBackend) Sync() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.syncs++
	return nil
}

func (m *memBackend) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

func startTarget(t *testing.T, cfg Config) (addr string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if cfg.IQN == "" {
		cfg.IQN = "iqn.2024-01.netbar:test"
	}
	cfg.Logf = func(format string, args ...any) { t.Logf(format, args...) }
	srv := NewServer(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = srv.Serve(ctx, ln)
		close(done)
	}()
	return ln.Addr().String(), func() {
		cancel()
		<-done
	}
}

func TestTargetWithoutCHAP(t *testing.T) {
	b := newMemBackend(2 << 20) // 2 MiB, 4096 sectors
	var opened string
	addr, stop := startTarget(t, Config{
		Open: func(initiator string) (Backend, error) {
			opened = initiator
			return b, nil
		},
	})
	defer stop()

	cl, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A01",
		TargetName:    "iqn.2024-01.netbar:test",
	})
	if err != nil {
		t.Fatalf("dial/login: %v", err)
	}
	defer cl.Close()
	if opened != "iqn.2024-01.netbar:A01" {
		t.Fatalf("Open got initiator %q", opened)
	}
	keys := cl.LoginKeys()
	if keys["maxburstlength"] != "262144" || keys["initialr2t"] != "Yes" || keys["immediatedata"] != "Yes" {
		t.Fatalf("unexpected negotiated keys: %v", keys)
	}

	inquiry, err := cl.Inquiry()
	if err != nil {
		t.Fatalf("inquiry: %v", err)
	}
	if !bytes.HasPrefix(inquiry[8:], []byte("NETBAR  ")) || !bytes.Contains(inquiry, []byte("DISKLESS DISK")) {
		t.Fatalf("unexpected inquiry: %q", inquiry)
	}
	last, bs, err := cl.ReadCapacity10()
	if err != nil || bs != 512 || last != 4095 {
		t.Fatalf("capacity10: last=%d bs=%d err=%v", last, bs, err)
	}
	last16, bs16, err := cl.ReadCapacity16()
	if err != nil || bs16 != 512 || last16 != 4095 {
		t.Fatalf("capacity16: last=%d bs=%d err=%v", last16, bs16, err)
	}

	// Immediate write + read back.
	block := bytes.Repeat([]byte{0xA5}, 512)
	if err := cl.Write10(3, block, true); err != nil {
		t.Fatalf("write10 immediate: %v", err)
	}
	got, err := cl.Read10(3, 1)
	if err != nil {
		t.Fatalf("read10: %v", err)
	}
	if !bytes.Equal(got, block) {
		t.Fatalf("read back mismatch")
	}

	// Solicited write through R2T (larger than one Data-Out PDU).
	big := make([]byte, 200*1024)
	for i := range big {
		big[i] = byte(i)
	}
	if err := cl.Write10(10, big, false); err != nil {
		t.Fatalf("write10 r2t: %v", err)
	}
	gotBig, err := cl.Read10(10, uint16(len(big)/512))
	if err != nil {
		t.Fatalf("read10 big: %v", err)
	}
	if !bytes.Equal(gotBig, big) {
		t.Fatalf("big read back mismatch (len=%d)", len(gotBig))
	}

	// SYNCHRONIZE CACHE and NOP / Text.
	if err := cl.SyncCache(); err != nil {
		t.Fatalf("sync cache: %v", err)
	}
	b.mu.Lock()
	syncs := b.syncs
	b.mu.Unlock()
	if syncs != 1 {
		t.Fatalf("Sync called %d times", syncs)
	}
	pong, err := cl.NOP([]byte("ping"))
	if err != nil || string(pong) != "ping" {
		t.Fatalf("NOP pong=%q err=%v", pong, err)
	}
	txt, err := cl.Text(map[string]string{"SendTargets": "All"})
	if err != nil || txt["targetname"] != "iqn.2024-01.netbar:test" {
		t.Fatalf("SendTargets=%v err=%v", txt, err)
	}

	// Out-of-range and unsupported CDB return CHECK CONDITION with sense.
	_, status, sns, err := cl.RawSCSI([]byte{0x28, 0, 0, 0, 0xff, 0xff, 0, 0, 1, 0}, 512, nil, false)
	if err != nil || status != StatusCheckCondition || len(sns) < 18 || sns[12] != 0x21 {
		t.Fatalf("out of range status=0x%02x sense=%x err=%v", status, sns, err)
	}
	_, status, sns, err = cl.RawSCSI([]byte{0xFF, 0, 0, 0, 0, 0}, 0, nil, false)
	if err != nil || status != StatusCheckCondition || sns[12] != 0x20 {
		t.Fatalf("unknown op status=0x%02x sense=%x err=%v", status, sns, err)
	}

	if err := cl.Logout(); err != nil {
		t.Fatalf("logout: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	b.mu.Lock()
	closed := b.closed
	b.mu.Unlock()
	if !closed {
		t.Fatalf("backend not closed after logout")
	}
}

func TestTargetCHAP(t *testing.T) {
	b := newMemBackend(1 << 20)
	addr, stop := startTarget(t, Config{
		CHAPUser:   "netbar",
		CHAPSecret: "s3cr3t",
		Open: func(string) (Backend, error) {
			return b, nil
		},
	})
	defer stop()

	if _, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A01",
		TargetName:    "iqn.2024-01.netbar:test",
		CHAPUser:      "netbar",
		CHAPSecret:    "wrong",
	}); err == nil {
		t.Fatalf("expected login failure with wrong CHAP secret")
	}
	cl, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A01",
		TargetName:    "iqn.2024-01.netbar:test",
		CHAPUser:      "netbar",
		CHAPSecret:    "s3cr3t",
	})
	if err != nil {
		t.Fatalf("CHAP login failed: %v", err)
	}
	defer cl.Close()
	if _, err := cl.Inquiry(); err != nil {
		t.Fatalf("inquiry after CHAP: %v", err)
	}
}

func TestTargetDiscoveryAndLoginErrors(t *testing.T) {
	b := newMemBackend(1 << 20)
	addr, stop := startTarget(t, Config{
		Open: func(string) (Backend, error) { return b, nil },
	})
	defer stop()

	cl, err := iscsitest.Dial(addr, iscsitest.Options{Discovery: true})
	if err != nil {
		t.Fatalf("discovery login: %v", err)
	}
	keys, err := cl.Text(map[string]string{"SendTargets": "All"})
	if err != nil || keys["targetname"] != "iqn.2024-01.netbar:test" {
		t.Fatalf("discovery SendTargets=%v err=%v", keys, err)
	}
	_ = cl.Logout()
	_ = cl.Close()

	if _, err := iscsitest.Dial(addr, iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A02",
		TargetName:    "iqn.2024-01.netbar:other",
	}); err == nil {
		t.Fatalf("expected login failure for unknown target")
	}

	// Backend open failure rejects login.
	addr2, stop2 := startTarget(t, Config{
		Open: func(string) (Backend, error) { return nil, errors.New("denied") },
	})
	defer stop2()
	if _, err := iscsitest.Dial(addr2, iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A03",
		TargetName:    "iqn.2024-01.netbar:test",
	}); err == nil {
		t.Fatalf("expected login failure when backend open fails")
	}
}

func TestCHAPResponseVector(t *testing.T) {
	got := chapResponse(0x01, "secret", []byte{0x02, 0x03})
	if len(got) != 16 {
		t.Fatalf("md5 length %d", len(got))
	}
	if !verifyCHAP("u", "0x"+hexString(got), 0x01, []byte{0x02, 0x03}, "u", "secret") {
		t.Fatalf("verifyCHAP rejected valid response")
	}
	if verifyCHAP("u", "0x"+hexString(got), 0x01, []byte{0x02, 0x03}, "u", "other") {
		t.Fatalf("verifyCHAP accepted wrong secret")
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = digits[v>>4]
		out[i*2+1] = digits[v&0x0f]
	}
	return string(out)
}
