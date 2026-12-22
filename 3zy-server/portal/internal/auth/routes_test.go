package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"netbar-common/authkit"
	"netbar-server/internal/store"
)

// TestRegisterNoRouteConflict mounts all routes on a real ServeMux. Go's mux
// panics on ambiguous patterns, so this catches route regressions at test time
// (handler-level tests alone do not register the mux).
func TestRegisterNoRouteConflict(t *testing.T) {
	m, _ := newTestManager(t)
	mux := http.NewServeMux()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("route registration panicked: %v", r)
		}
	}()
	m.Register(mux)
}

// TestQRPngRendersPayload verifies the PNG endpoint returns an actual image
// and that the payload points at a scannable /qrlogin URL (not the old
// https://idc.local placeholder), using the request Host as the base.
func TestQRPngRendersPayload(t *testing.T) {
	m, st := newTestManager(t)
	ticket, hash, _ := authkit.NewToken(PrefixQR)
	now := time.Now()
	_ = st.SaveQR(store.QRChallenge{TicketHash: hash, Scene: "staff_login", EndRef: "console",
		State: "pending", StoreID: "store-001", CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(time.Minute).Format(time.RFC3339)})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/auth/qr/png?ticket="+ticket, nil)
	req.Host = "192.168.1.10:19001"
	m.handleQRPng(rr, req)
	if rr.Code != 200 {
		t.Fatalf("png status: %d %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type: %s", ct)
	}
	// PNG magic bytes.
	if !strings.HasPrefix(rr.Body.String(), "\x89PNG") {
		t.Fatal("body is not a PNG")
	}
	if scene := rr.Header().Get("X-QR-Scene"); scene != "staff_login" {
		t.Fatalf("scene header: %s", scene)
	}

	// The payload derived from the request Host must be scannable.
	payload := m.qrPayload(req, "store-001", "staff_login", ticket)
	if !strings.HasPrefix(payload, "http://192.168.1.10:19001/qrlogin?") {
		t.Fatalf("payload: %s", payload)
	}
	if !strings.Contains(payload, "ticket="+ticket) {
		t.Fatalf("payload missing ticket: %s", payload)
	}
}

// TestQRPngWithConfiguredBase verifies -qr-base overrides the request Host.
func TestQRPngWithConfiguredBase(t *testing.T) {
	m, _ := newTestManager(t)
	m.SetQRBase("https://idc.example.com/")
	req := httptest.NewRequest("GET", "/x", nil)
	req.Host = "127.0.0.1:19001"
	payload := m.qrPayload(req, "store-001", "seat_login", "nbp_q_test")
	if !strings.HasPrefix(payload, "https://idc.example.com/qrlogin?") {
		t.Fatalf("payload: %s", payload)
	}
}
