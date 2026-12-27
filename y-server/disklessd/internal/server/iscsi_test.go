package server

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"disklessd/internal/vmtest"
	"netbar-common/iscsi"
	"netbar-common/iscsi/iscsitest"
)

func TestMachineIDFromInitiator(t *testing.T) {
	prefix := "iqn.2024-01.netbar:"
	cases := map[string]string{
		"iqn.2024-01.netbar:A01":                   "A01",
		"iqn.1991-05.com.microsoft:pc-01":          "pc-01",
		"iqn.2024-01.netbar:seat 01":               "seat-01",
		"iqn.2024-01.netbar:weird/name":            "weird-name",
		"":                                         "",
		"iqn.2024-01.netbar:":                      "",
	}
	for in, want := range cases {
		if got := MachineIDFromInitiator(in, prefix); got != want {
			t.Errorf("MachineIDFromInitiator(%q) = %q, want %q", in, got, want)
		}
	}
	if got := MachineIDFromInitiator("iqn.2024-01.netbar:A01", ""); got != "A01" {
		t.Errorf("without prefix got %q", got)
	}
}

func TestISCSIBackendReadWriteReset(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := New(dataDir, "http://127.0.0.1:1", false, 1) // 1MB chunks for fast test
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.CreateImage("testimg", 1); err != nil { // 1GB sparse image
		t.Fatalf("create image: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := srv.ISCSITarget(ISCSIOptions{
		IQN:             "iqn.2024-01.netbar:diskless",
		InitiatorPrefix: "iqn.2024-01.netbar:",
		Logf:            func(format string, args ...any) { t.Logf(format, args...) },
	})
	done := make(chan struct{})
	go func() {
		_ = target.Serve(ctx, ln)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()

	cl, err := iscsitest.Dial(ln.Addr().String(), iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A01",
		TargetName:    "iqn.2024-01.netbar:diskless",
	})
	if err != nil {
		t.Fatalf("dial/login: %v", err)
	}
	defer cl.Close()

	if _, err := cl.Inquiry(); err != nil {
		t.Fatalf("inquiry: %v", err)
	}
	last, bs, err := cl.ReadCapacity10()
	if err != nil {
		t.Fatalf("capacity: %v", err)
	}
	if bs != 512 || last != (1<<30)/512-1 {
		t.Fatalf("capacity last=%d bs=%d", last, bs)
	}

	// Session must have been created for machine A01.
	sessions := srv.ListSessions()
	if len(sessions) != 1 || sessions[0]["machine_id"] != "A01" || sessions[0]["image"] != "testimg" {
		t.Fatalf("sessions after login: %v", sessions)
	}
	sid := sessions[0]["id"].(string)

	// Write A at LBA 8 (inside chunk 0), then B at LBA 9 (same chunk, read-modify-write).
	blockA := bytes.Repeat([]byte{0x11}, 512)
	blockB := bytes.Repeat([]byte{0x22}, 512)
	if err := cl.Write10(8, blockA, true); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if err := cl.Write10(9, blockB, false); err != nil {
		t.Fatalf("write B: %v", err)
	}
	got, err := cl.Read10(8, 2)
	if err != nil {
		t.Fatalf("read A+B: %v", err)
	}
	if !bytes.Equal(got[:512], blockA) || !bytes.Equal(got[512:], blockB) {
		t.Fatalf("read back mismatch")
	}
	// Unwritten area remains zero.
	zeros, err := cl.Read10(0, 2)
	if err != nil {
		t.Fatalf("read zeros: %v", err)
	}
	for i, b := range zeros {
		if b != 0 {
			t.Fatalf("byte %d = 0x%02x, want 0", i, b)
		}
	}

	// Diff chunk on the server side must contain the written sectors.
	chunk0, err := srv.ReadChunk(sid, 0, true)
	if err != nil {
		t.Fatalf("server read chunk: %v", err)
	}
	if !bytes.Equal(chunk0[8*512:9*512], blockA) || !bytes.Equal(chunk0[9*512:10*512], blockB) {
		t.Fatalf("server diff chunk missing written data")
	}
	if !bytes.Equal(chunk0[10*512:11*512], make([]byte, 512)) {
		t.Fatalf("server diff chunk overwrote neighboring sector")
	}

	// Reset clears diff and reads fall back to the blank base image.
	if err := srv.ResetSession(sid); err != nil {
		t.Fatalf("reset: %v", err)
	}
	after, err := cl.Read10(8, 1)
	if err != nil {
		t.Fatalf("read after reset: %v", err)
	}
	if !bytes.Equal(after, make([]byte, 512)) {
		t.Fatalf("data still present after reset")
	}

	// Logout closes cleanly.
	if err := cl.Logout(); err != nil {
		t.Fatalf("logout: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
}

func TestISCSILoginRejectsMissingImage(t *testing.T) {
	srv, err := New(t.TempDir(), "http://127.0.0.1:1", false, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.CreateImage("only", 1); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := srv.ISCSITarget(ISCSIOptions{
		IQN:             "iqn.2024-01.netbar:diskless",
		InitiatorPrefix: "iqn.2024-01.netbar:",
		Image:           "missing-image",
		Logf:            func(string, ...any) {},
	})
	go func() { _ = target.Serve(ctx, ln) }()
	if _, err := iscsitest.Dial(ln.Addr().String(), iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:A02",
		TargetName:    "iqn.2024-01.netbar:diskless",
	}); err == nil {
		t.Fatalf("expected login failure when image does not exist")
	}
	// Ensure the iSCSI package constant check compiles against StatusGood.
	_ = iscsi.StatusGood
}

// TestISCSIProbeBootSector 覆盖虚拟机测试的磁盘路径：探针镜像放入母盘目录后，
// iSCSI 发起端以机位 IQN 登录，容量与首扇区必须与探针一致，且自动挂载会话。
func TestISCSIProbeBootSector(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "images", "vm-probe.img"), vmtest.Image(0), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := New(dataDir, "http://127.0.0.1:1", false, 4)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := srv.ISCSITarget(ISCSIOptions{
		IQN:             "iqn.2024-01.netbar:diskless",
		InitiatorPrefix: "iqn.2024-01.netbar:",
		Image:           "vm-probe",
		Logf:            func(format string, args ...any) { t.Logf(format, args...) },
	})
	done := make(chan struct{})
	go func() {
		_ = target.Serve(ctx, ln)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()

	cl, err := iscsitest.Dial(ln.Addr().String(), iscsitest.Options{
		InitiatorName: "iqn.2024-01.netbar:VM-PC-01",
		TargetName:    "iqn.2024-01.netbar:diskless",
	})
	if err != nil {
		t.Fatalf("dial/login: %v", err)
	}
	defer cl.Close()

	last, bs, err := cl.ReadCapacity10()
	if err != nil {
		t.Fatalf("capacity: %v", err)
	}
	wantLast := uint32(vmtest.DefaultImageSize/512 - 1)
	if bs != 512 || last != wantLast {
		t.Fatalf("capacity last=%d bs=%d, want last=%d bs=512", last, bs, wantLast)
	}
	sec, err := cl.Read10(0, 1)
	if err != nil {
		t.Fatalf("read boot sector: %v", err)
	}
	if !bytes.Equal(sec, vmtest.BootSector()) {
		t.Fatalf("boot sector from iSCSI does not match vmtest.BootSector()")
	}

	sessions := srv.ListSessions()
	if len(sessions) != 1 {
		t.Fatalf("sessions = %v, want 1", sessions)
	}
	if sessions[0]["machine_id"] != "VM-PC-01" || sessions[0]["image"] != "vm-probe" || sessions[0]["dirty_chunks"] != 0 {
		t.Fatalf("unexpected session: %v", sessions[0])
	}
	sid := sessions[0]["id"].(string)
	if err := srv.ResetSession(sid); err != nil {
		t.Fatalf("reset session: %v", err)
	}
	if err := cl.Logout(); err != nil {
		t.Fatalf("logout: %v", err)
	}
}
