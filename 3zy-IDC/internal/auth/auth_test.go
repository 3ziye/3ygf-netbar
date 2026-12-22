package auth

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"netbar-common/authkit"
	"netbar-idc/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(t.TempDir(), t.TempDir()+"/idcd.db", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, Config{Demo: true, Secrets: map[string]string{}, WithAdmin: nil})
}

func TestUserIDAndPhone(t *testing.T) {
	a := authkit.UserID("13800138000")
	b := authkit.UserID("+86 138-0013-8000")
	if a != b {
		t.Fatal("phone normalization failed")
	}
}

func TestWechatLoginDemoAndPhoneBind(t *testing.T) {
	s := newTestServer(t)
	// wx.login
	body, _ := json.Marshal(map[string]any{"code": "demo-code-1"})
	rr := httptest.NewRecorder()
	s.handleWechatLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	if rr.Code != 200 {
		t.Fatalf("login: %d %s", rr.Code, rr.Body.String())
	}
	var login struct {
		Token      string `json:"token"`
		NeedPhone  bool   `json:"need_phone"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &login)
	if !login.NeedPhone || login.Token == "" {
		t.Fatalf("login body: %s", rr.Body.String())
	}
	// bind phone (demo: pass phone directly)
	ph, _ := json.Marshal(map[string]any{"phone": "13800138000"})
	rr = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", strings.NewReader(string(ph)))
	req.Header.Set("Authorization", "Bearer "+login.Token)
	s.handleWechatPhone(rr, req)
	if rr.Code != 200 {
		t.Fatalf("phone: %d %s", rr.Code, rr.Body.String())
	}
	var pb struct {
		UserID string `json:"user_id"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &pb)
	if pb.UserID != authkit.UserID("13800138000") || !strings.HasPrefix(pb.Token, PrefixMobile) {
		t.Fatalf("phone body: %s", rr.Body.String())
	}
	// me with the bound token
	uid, _, ok := s.checkMobileToken(pb.Token)
	if !ok || uid != pb.UserID {
		t.Fatal("bound token invalid")
	}
}

func TestOTPVerify(t *testing.T) {
	s := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"phone": "13900139000"})
	rr := httptest.NewRecorder()
	s.handleOTPSend(rr, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	if rr.Code != 200 {
		t.Fatalf("otp send: %d", rr.Code)
	}
	var sent struct {
		DemoCode string `json:"demo_code"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sent)
	if sent.DemoCode == "" {
		t.Fatal("no demo code")
	}
	body, _ = json.Marshal(map[string]any{"phone": "13900139000", "code": sent.DemoCode})
	rr = httptest.NewRecorder()
	s.handleOTPVerify(rr, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	if rr.Code != 200 {
		t.Fatalf("otp verify: %d %s", rr.Code, rr.Body.String())
	}
}

func TestHMAServerLoginAndNonce(t *testing.T) {
	s := newTestServer(t)
	secret := "server-secret-xyz"
	s.st.SaveServerSecretHash("store-001", authkit.Hash(secret))
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := randomHex(8)
	msg := "login\nstore-001\n" + ts + "\n" + nonce
	sig := authkit.Sign(authkit.Hash(secret), msg) // HMAC key = stored hash

	call := func(sig, nonce string) int {
		body, _ := json.Marshal(map[string]any{"server_id": "store-001", "name": "店", "ts": ts, "nonce": nonce, "sig": sig})
		rr := httptest.NewRecorder()
		s.handleServerLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
		return rr.Code
	}
	if code := call(sig, nonce); code != 200 {
		t.Fatalf("login: %d", code)
	}
	// Replay same nonce -> 401.
	if code := call(sig, nonce); code != 401 {
		t.Fatalf("replay: %d", code)
	}
	// Bad sig -> 401.
	if code := call("bad", randomHex(8)); code != 401 {
		t.Fatalf("bad sig: %d", code)
	}
}

func TestEnrollFlow(t *testing.T) {
	s := newTestServer(t)
	// Portal creates an enroll request.
	rid := randomHex(8)
	proof := authkit.Hash("rid-secret")
	body, _ := json.Marshal(map[string]any{"rid": rid, "proof_hash": proof, "name": "网咖"})
	rr := httptest.NewRecorder()
	s.handleCreateEnrollRequest(rr, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	if rr.Code != 200 {
		t.Fatalf("create: %d", rr.Code)
	}
	// Poll before approval -> pending.
	rr = httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/?rid="+rid, nil)
	req.Header.Set("X-NB-Proof", proof)
	s.handleEnrollPoll(rr, req)
	if !strings.Contains(rr.Body.String(), "pending") {
		t.Fatalf("poll pending: %s", rr.Body.String())
	}
	// Super approves.
	req = httptest.NewRequest("POST", "/", strings.NewReader(`{"server_id":"store-002","admin_id":"a1"}`))
	req.SetPathValue("rid", rid)
	rr = httptest.NewRecorder()
	s.handleEnrollApprove(rr, req)
	if rr.Code != 200 {
		t.Fatalf("approve: %d %s", rr.Code, rr.Body.String())
	}
	var ap struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &ap)
	if ap.Code == "" {
		t.Fatal("no code")
	}
	// Poll after approval -> code (one-time).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/?rid="+rid, nil)
	req.Header.Set("X-NB-Proof", proof)
	s.handleEnrollPoll(rr, req)
	var pol struct {
		Status string `json:"status"`
		Code   string `json:"code"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &pol)
	if pol.Status != "approved" || pol.Code != ap.Code {
		t.Fatalf("poll approved: %s", rr.Body.String())
	}
	// Second poll has no code.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/?rid="+rid, nil)
	req.Header.Set("X-NB-Proof", proof)
	s.handleEnrollPoll(rr, req)
	pol = struct {
		Status string `json:"status"`
		Code   string `json:"code"`
	}{}
	_ = json.Unmarshal(rr.Body.Bytes(), &pol)
	if pol.Code != "" {
		t.Fatalf("code not consumed: %s", rr.Body.String())
	}
}

func TestPushOnline(t *testing.T) {
	s := newTestServer(t)
	s.st.SaveServerSecretHash("store-001", "secret-hash")
	s.hub.take("store-001")                                           // currently polling
	s.hub.take("store-002")                                           // stale: long-polled long ago
	s.hub.lastSeen["store-002"] = time.Now().Add(-2 * time.Minute)
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if msg, ok := s.hub.take("store-001"); ok {
				if msg.Type != "sync" {
					t.Errorf("unexpected msg type %q", msg.Type)
				}
				s.hub.reply(msg.ID, ChannelReply{OK: true, Data: map[string]any{"downloaded": 3}})
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	results := s.PushOnline("sync", map[string]any{"source": "test"}, 2*time.Second)
	if len(results) != 1 || results[0].ServerID != "store-001" || !results[0].OK {
		t.Fatalf("push online: %+v", results)
	}
}

func TestChannelSendReply(t *testing.T) {
	s := newTestServer(t)
	s.st.SaveServerSecretHash("store-001", "secret-hash")
	go func() {
		time.Sleep(50 * time.Millisecond)
		if msg, ok := s.hub.take("store-001"); ok {
			s.hub.reply(msg.ID, ChannelReply{OK: true, Data: map[string]any{"status": "pending"}})
		}
	}()
	reply, ok := s.hub.send("store-001", "qr.lookup", map[string]any{"ticket": "nbp_q_x"}, "secret-hash", 2*time.Second)
	if !ok || !reply.OK {
		t.Fatalf("channel reply: %+v ok=%v", reply, ok)
	}
}
