package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"netbar-common/authkit"
	"netbar-server/internal/store"
)

func newTestManager(t *testing.T) (*Manager, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir()+"/auth.db", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, "store-001", "strict"), st
}

func TestTokenIssueVerifyRevoke(t *testing.T) {
	m, _ := newTestManager(t)
	tok, _, err := m.IssueUser("u_alice", "manager", "store-001", "alice", map[string]any{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tok, PrefixUser) {
		t.Fatalf("token prefix: %s", tok[:8])
	}
	id := m.Verify(tok)
	if id == nil || id.Subject != "u_alice" || id.Role != "manager" {
		t.Fatalf("verify: %+v", id)
	}
	// Only the hash is stored, never the plaintext.
	rec, _ := m.st.Token(authkit.Hash(tok))
	if rec == nil || rec.Hash != authkit.Hash(tok) {
		t.Fatal("token hash not stored")
	}
	if err := m.Revoke(tok); err != nil {
		t.Fatal(err)
	}
	if m.Verify(tok) != nil {
		t.Fatal("revoked token still valid")
	}
}

func TestEndLoginHMAC(t *testing.T) {
	m, st := newTestManager(t)
	secret := "s3cr3t-end-key"
	if err := st.UpsertEnd(store.End{EndID: "A01", Kind: "machine", SecretHash: authkit.Hash(secret), Enabled: true}); err != nil {
		t.Fatal(err)
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	// The HMAC key is SHA256(end_secret) == the stored secret_hash.
	msg := "end-login\nA01\n" + ts
	sig := authkit.Sign(authkit.Hash(secret), msg)
	tok, _, err := m.EndLogin("A01", ts, sig)
	if err != nil {
		t.Fatal(err)
	}
	id := m.Verify(tok)
	if id == nil || id.Kind != "machine" || id.Subject != "A01" {
		t.Fatalf("end identity: %+v", id)
	}
	// Bad signature rejected.
	if _, _, err := m.EndLogin("A01", ts, "deadbeef"); err == nil {
		t.Fatal("bad sig accepted")
	}
	// Stale timestamp rejected.
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	msg2 := "end-login\nA01\n" + old
	if _, _, err := m.EndLogin("A01", old, authkit.Sign(authkit.Hash(secret), msg2)); err == nil {
		t.Fatal("stale ts accepted")
	}
}

func TestRequireRoleAndKind(t *testing.T) {
	m, _ := newTestManager(t)
	mode := m.mode
	_ = mode
	h := m.Require("cashier")(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	})
	// No token in strict mode -> 401.
	rr := httptest.NewRecorder()
	h(rr, httptest.NewRequest("GET", "/x", nil))
	if rr.Code != 401 {
		t.Fatalf("no token: %d", rr.Code)
	}
	// Customer token -> 403 (needs cashier).
	cust, _, _ := m.IssueUser("u_c", "customer", "store-001", "", nil, time.Hour)
	rr = httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Authorization", "Bearer "+cust)
	h(rr, req)
	if rr.Code != 403 {
		t.Fatalf("customer: %d", rr.Code)
	}
	// Manager token -> 204.
	mgr, _, _ := m.IssueUser("u_m", "manager", "store-001", "", nil, time.Hour)
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Authorization", "Bearer "+mgr)
	h(rr, req)
	if rr.Code != 204 {
		t.Fatalf("manager: %d", rr.Code)
	}
}

func TestRequireEndKind(t *testing.T) {
	m, _ := newTestManager(t)
	h := m.Require("", "machine")(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	board, _, _ := m.IssueEnd("board-01", "board", "store-001", time.Hour)
	mach, _, _ := m.IssueEnd("A01", "machine", "store-001", time.Hour)
	for _, tc := range []struct {
		tok  string
		want int
	}{
		{board, 403}, {mach, 204},
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/x", nil)
		req.Header.Set("Authorization", "Bearer "+tc.tok)
		h(rr, req)
		if rr.Code != tc.want {
			t.Fatalf("kind: got %d want %d", rr.Code, tc.want)
		}
	}
}

func TestQRFlowSeatLogin(t *testing.T) {
	m, st := newTestManager(t)
	// Grant a customer in this store.
	_ = st.UpsertGrant(store.Grant{UserID: "u_bob", StoreID: "store-001", Role: "customer", Account: "M001"})
	// Create a QR ticket for a machine.
	ticket, hash, err := authkit.NewToken(PrefixQR)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_ = st.SaveQR(store.QRChallenge{
		TicketHash: hash, Scene: "seat_login", EndRef: "A01", State: "pending",
		StoreID: "store-001", CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(120 * time.Second).Format(time.RFC3339),
	})

	// Approve as the customer (relayed identity in body).
	body, _ := json.Marshal(map[string]any{"confirm": true, "user_id": "u_bob"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/auth/qr/"+ticket+"/approve", strings.NewReader(string(body)))
	req.SetPathValue("ticket", ticket)
	m.handleQRApprove(rr, req)
	if rr.Code != 200 {
		t.Fatalf("approve: %d %s", rr.Code, rr.Body.String())
	}

	// Poll consumes the token.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/auth/qr/challenges/"+ticket, nil)
	req.SetPathValue("ticket", ticket)
	m.handleQRPoll(rr, req)
	if rr.Code != 200 {
		t.Fatalf("poll: %d", rr.Code)
	}
	var out struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out.Status != "approved" || !strings.HasPrefix(out.Token, PrefixUser) {
		t.Fatalf("poll body: %s", rr.Body.String())
	}
	id := m.Verify(out.Token)
	if id == nil || id.Role != "customer" || id.Bind["machine_id"] != "A01" {
		t.Fatalf("seat identity: %+v", id)
	}
	// Second poll has no token (single-use).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/auth/qr/challenges/"+ticket, nil)
	req.SetPathValue("ticket", ticket)
	m.handleQRPoll(rr, req)
	out = struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out.Token != "" || out.Status != "consumed" {
		t.Fatalf("replay: %s", rr.Body.String())
	}
}

func TestQRStaffLoginRejectsCustomer(t *testing.T) {
	m, st := newTestManager(t)
	_ = st.UpsertGrant(store.Grant{UserID: "u_c", StoreID: "store-001", Role: "customer"})
	ticket, hash, _ := authkit.NewToken(PrefixQR)
	now := time.Now()
	_ = st.SaveQR(store.QRChallenge{TicketHash: hash, Scene: "staff_login", EndRef: "console", State: "pending",
		StoreID: "store-001", CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(120 * time.Second).Format(time.RFC3339)})
	body, _ := json.Marshal(map[string]any{"confirm": true, "user_id": "u_c"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/auth/qr/"+ticket+"/approve", strings.NewReader(string(body)))
	req.SetPathValue("ticket", ticket)
	m.handleQRApprove(rr, req)
	if rr.Code != 403 {
		t.Fatalf("customer approving staff_login: %d %s", rr.Code, rr.Body.String())
	}
}

func TestPasswordHashVerify(t *testing.T) {
	h := hashPassword("correct horse")
	if !strings.HasPrefix(h, "pbkdf2$") {
		t.Fatalf("format: %s", h)
	}
	if !verifyPassword(h, "correct horse") {
		t.Fatal("valid password rejected")
	}
	if verifyPassword(h, "wrong") {
		t.Fatal("wrong password accepted")
	}
}

// TestUserIDStable ensures the same phone always derives the same user_id.
func TestUserIDStable(t *testing.T) {
	a := authkit.UserID("13800138000")
	b := authkit.UserID("+86 138-0013-8000")
	if a != b {
		t.Fatalf("phone normalization: %s != %s", a, b)
	}
	if !strings.HasPrefix(a, "u_") || len(a) != 18 {
		t.Fatalf("user id: %s", a)
	}
}
