package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"netbar-common/httpx"
	"y-IDC/internal/store"
	"netbar-common/authkit"
)

func newTestSMSWebhookServer(t *testing.T, status int) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.Open(t.TempDir(), t.TempDir()+"/idcd.db", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["phone"] == "" || req["code"] == "" {
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(hook.Close)
	return New(st, Config{Demo: false, Secrets: map[string]string{}, SMSWebhook: hook.URL}), hook
}

func TestOTPSendWebhook(t *testing.T) {
	s, _ := newTestSMSWebhookServer(t, 200)
	body := `{"phone":"13800138000"}`
	rr := httptest.NewRecorder()
	s.handleOTPSend(rr, httptest.NewRequest("POST", "/", strings.NewReader(body)))
	if rr.Code != 200 {
		t.Fatalf("webhook send: %d %s", rr.Code, rr.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["ok"] != true {
		t.Fatalf("webhook response must not carry demo_code: %v", out)
	}
	if _, ok := out["demo_code"]; ok {
		t.Fatalf("non-demo mode must not leak the code: %v", out)
	}

	// 验证码仍保存（用于 handleOTPVerify）。
	e, _ := s.st.OTP("13800138000")
	if e == nil || e.CodeHash == "" {
		t.Fatal("otp entry must be saved")
	}

	// Webhook 失败必须 502，避免用户以为已发送。
	s2, _ := newTestSMSWebhookServer(t, 500)
	rr2 := httptest.NewRecorder()
	s2.handleOTPSend(rr2, httptest.NewRequest("POST", "/", strings.NewReader(body)))
	if rr2.Code != 502 {
		t.Fatalf("failed webhook must be 502: %d", rr2.Code)
	}
}

func TestStoreActionWhitelist(t *testing.T) {
	s := newTestServer(t)
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/mobile/store/srv1/evil.action", strings.NewReader(`{}`))
	r.SetPathValue("server", "srv1")
	r.SetPathValue("action", "evil.action")
	s.handleStoreAction(rr, r)
	if rr.Code != 400 {
		t.Fatalf("non-whitelisted action must be 400: %d %s", rr.Code, rr.Body.String())
	}

	// 白名单动作但门店未注册连接 -> 504（由 hub 超时/离线返回）。
	rr2 := httptest.NewRecorder()
	r2 := httptest.NewRequest("POST", "/", strings.NewReader(`{}`))
	r2.SetPathValue("server", "srv-offline")
	r2.SetPathValue("action", "store.overview")
	s.handleStoreAction(rr2, r2)
	if rr2.Code != 504 {
		t.Fatalf("offline store must be 504: %d %s", rr2.Code, rr2.Body.String())
	}
}

// TestOneTapLogin：一键登录换号链路（手机端 SDK token -> 取号服务 -> 手机号 -> 令牌）。
func TestOneTapLogin(t *testing.T) {
	st, err := store.Open(t.TempDir(), t.TempDir()+"/idcd.db", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	// 模拟聚合取号服务：POST {token} -> {phone}；token 含 "bad" 时返回错误。
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		tok, _ := req["token"].(string)
		if strings.Contains(tok, "bad") {
			httpx.WriteJSON(w, 400, map[string]any{"error": "token expired"})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"phone": "13900009999"})
	}))
	t.Cleanup(provider.Close)

	s := New(st, Config{Demo: false, Secrets: map[string]string{}, OneTapURL: provider.URL})

	// 未配置取号服务 -> 503（手机端降级短信 OTP）。
	sNoCfg := New(st, Config{Demo: false, Secrets: map[string]string{}})
	rr := httptest.NewRecorder()
	sNoCfg.handleOneTapLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"t1"}`)))
	if rr.Code != 503 {
		t.Fatalf("unconfigured one-tap must be 503: %d %s", rr.Code, rr.Body.String())
	}

	// 正常换号 -> 签发手机令牌。
	rr = httptest.NewRecorder()
	s.handleOneTapLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"tok-1"}`)))
	if rr.Code != 200 {
		t.Fatalf("one-tap login: %d %s", rr.Code, rr.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	tok, _ := out["token"].(string)
	if !strings.HasPrefix(tok, "nbi_u_") {
		t.Fatalf("one-tap must issue nbi_u_ token: %v", out)
	}
	wantID := authkit.UserID("13900009999")
	if out["user_id"] != wantID {
		t.Fatalf("user_id derived from phone: got %v want %v", out["user_id"], wantID)
	}

	// 取号服务报错 -> 502。
	rr = httptest.NewRecorder()
	s.handleOneTapLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"bad-token"}`)))
	if rr.Code != 502 {
		t.Fatalf("provider failure must be 502: %d %s", rr.Code, rr.Body.String())
	}

	// 缺 token -> 400。
	rr = httptest.NewRecorder()
	s.handleOneTapLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)))
	if rr.Code != 400 {
		t.Fatalf("missing token must be 400: %d", rr.Code)
	}

	// demo 模式：token 即手机号，离线可登。
	sDemo := New(st, Config{Demo: true, Secrets: map[string]string{}})
	rr = httptest.NewRecorder()
	sDemo.handleOneTapLogin(rr, httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"13800138066"}`)))
	if rr.Code != 200 {
		t.Fatalf("demo one-tap: %d %s", rr.Code, rr.Body.String())
	}
	out2 := map[string]any{}
	_ = json.Unmarshal(rr.Body.Bytes(), &out2)
	if out2["user_id"] != authkit.UserID("13800138066") {
		t.Fatalf("demo one-tap user: %v", out2)
	}
}
