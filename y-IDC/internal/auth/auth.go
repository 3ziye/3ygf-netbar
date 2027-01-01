// Package auth implements IDC's side of docs/PORTAL-AUTH.md: mobile phone
// identity (nbi_u_), store enrollment, HMAC server login (nbi_s_) and the
// signed outbound channel used to relay mini-program calls to a store portal.
package auth

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
	"y-IDC/internal/store"
)

const (
	PrefixMobile = "nbi_u_"
	PrefixStore  = "nbi_s_"
)

// Server holds auth state and dependencies. It is intentionally standalone so
// it can be unit-tested without the rest of idcd.
type Server struct {
	st         *store.Store
	appID      string
	appSecret  string
	smsWebhook string            // 可选：POST {phone, code} 的短信服务商 Webhook（NETBAR_SMS_WEBHOOK）
	onetapURL  string            // 可选：一键登录换号服务（NETBAR_ONETAP_URL），POST {token} -> {phone}
	demo       bool              // accept unconfigured WeChat codes / phone in dev
	secrets    map[string]string // server_id -> configured secret (compat)
	withAdmin   func(http.HandlerFunc) http.HandlerFunc
	loginTTL    time.Duration
	mobileTTL   time.Duration

	nonces  map[string]time.Time // server login nonce dedup (in-process, 10 min)
	hub     *ChannelHub
}

type Config struct {
	AppID      string
	AppSecret  string
	SMSWebhook string
	// OneTapURL 是「本机号码一键登录」的换号服务地址（NETBAR_ONETAP_URL）：
	// IDC POST {token}（手机端 SDK 从运营商网关取到的 access_token），
	// 服务方返回 {phone}。可为聚合认证服务或运营商直连的适配器；空 = 未启用，
	// 手机端降级短信 OTP。
	OneTapURL string
	Demo      bool
	Secrets   map[string]string
	// WithAdmin wraps super-admin-only endpoints (enroll approve / list). idcd
	// passes its existing X-Admin-Token middleware; nil means the routes are
	// left open (only acceptable in tests).
	WithAdmin func(http.HandlerFunc) http.HandlerFunc
}

func New(st *store.Store, cfg Config) *Server {
	s := &Server{
		st: st, appID: cfg.AppID, appSecret: cfg.AppSecret, smsWebhook: cfg.SMSWebhook,
		onetapURL: cfg.OneTapURL,
		demo: cfg.Demo, secrets: cfg.Secrets, loginTTL: time.Hour, mobileTTL: 24 * time.Hour,
		nonces: map[string]time.Time{},
	}
	if cfg.WithAdmin == nil {
		cfg.WithAdmin = func(h http.HandlerFunc) http.HandlerFunc { return h }
	}
	s.withAdmin = cfg.WithAdmin
	s.hub = NewChannelHub()
	return s
}

// Register mounts all auth endpoints on mux.
func (s *Server) Register(mux *http.ServeMux) {
	// Mobile identity (mini-program / H5)
	mux.HandleFunc("POST /api/mobile/wechat/login", s.handleWechatLogin)
	mux.HandleFunc("POST /api/mobile/wechat/phone", s.handleWechatPhone)
	mux.HandleFunc("POST /api/mobile/otp/send", s.handleOTPSend)
	mux.HandleFunc("POST /api/mobile/otp/verify", s.handleOTPVerify)
	mux.HandleFunc("POST /api/mobile/onetap/login", s.handleOneTapLogin)
	mux.HandleFunc("POST /api/mobile/qr/redeem", s.withMobile(s.handleQRRedeem))
	mux.HandleFunc("POST /api/mobile/store/{server}/{action}", s.withMobile(s.handleStoreAction))
	mux.HandleFunc("POST /api/mobile/logout", s.withMobile(s.handleMobileLogout))
	mux.HandleFunc("GET /api/mobile/me", s.withMobile(s.handleMobileMe))

	// Store enrollment + HMAC login + channel
	mux.HandleFunc("POST /api/server/enroll", s.handleEnroll)
	mux.HandleFunc("POST /api/server/enroll/request", s.handleCreateEnrollRequest)
	mux.HandleFunc("GET /api/server/enroll/poll", s.handleEnrollPoll)
	mux.HandleFunc("POST /api/admin/enroll/requests/{rid}/approve", s.withAdmin(s.handleEnrollApprove))
	mux.HandleFunc("GET /api/admin/enroll/requests", s.withAdmin(s.handleListEnrollRequests))
	mux.HandleFunc("POST /api/server/login", s.handleServerLogin)
	mux.HandleFunc("GET /api/server/channel", s.withStore(s.handleChannel))
	mux.HandleFunc("POST /api/server/channel/reply", s.withStore(s.handleChannelReply))
}

// issueMobile issues a nbi_u_ token for a person.
func (s *Server) issueMobile(userID string) (string, time.Time, error) {
	plain, hash, err := authkit.NewToken(PrefixMobile)
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().Add(s.mobileTTL)
	return plain, exp, s.st.SaveIDCToken(store.IDCToken{
		Hash: hash, UserID: userID, Kind: "u", ExpiresAt: exp.Format(time.RFC3339),
	})
}

// issueStore issues a nbi_s_ token for a store server.
func (s *Server) issueStore(serverID string) (string, time.Time, error) {
	plain, hash, err := authkit.NewToken(PrefixStore)
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().Add(s.loginTTL)
	// idcd's reporting endpoints (machines/license/stats/heartbeat) validate
	// X-Server-Token against the srvtoken:<server_id> entry, while the channel
	// uses the hashed idct:<hash> entry. Persist both with the same expiry.
	if err := s.st.SaveServerToken(serverID, plain, exp); err != nil {
		return "", time.Time{}, err
	}
	return plain, exp, s.st.SaveIDCToken(store.IDCToken{
		Hash: hash, UserID: serverID, Kind: "s", ExpiresAt: exp.Format(time.RFC3339),
	})
}

// verifyMobileAuth checks a Bearer nbi_u_ token from the request.
func (s *Server) verifyMobileAuth(r *http.Request) (userID string, tokenHash string, ok bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 8 || h[:7] != "Bearer " {
		return "", "", false
	}
	tok := h[7:]
	return s.checkMobileToken(tok)
}

func (s *Server) checkMobileToken(tok string) (userID, hash string, ok bool) {
	if !strings.HasPrefix(tok, PrefixMobile) {
		return "", "", false
	}
	hash = authkit.Hash(tok)
	t, err := s.st.IDCToken(hash)
	if err != nil || t == nil || t.Kind != "u" || t.RevokedAt != "" {
		return "", "", false
	}
	exp, err := time.Parse(time.RFC3339, t.ExpiresAt)
	if err != nil || time.Now().After(exp) {
		return "", "", false
	}
	return t.UserID, hash, true
}

// withStore wraps a handler that requires a valid nbi_s_ token.
func (s *Server) withStore(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		serverID, ok := s.verifyStoreAuth(r)
		if !ok {
			httpx.WriteJSON(w, 401, map[string]any{"error": "门店令牌无效"})
			return
		}
		ctx := context.WithValue(r.Context(), storeCtxKey{}, serverID)
		next(w, r.WithContext(ctx))
	}
}

type storeCtxKey struct{}

// verifyStoreAuth checks a Bearer nbi_s_ token; returns the server_id.
func (s *Server) verifyStoreAuth(r *http.Request) (serverID string, ok bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 8 || h[:7] != "Bearer " {
		return "", false
	}
	tok := h[7:]
	if !strings.HasPrefix(tok, PrefixStore) {
		return "", false
	}
	t, err := s.st.IDCToken(authkit.Hash(tok))
	if err != nil || t == nil || t.Kind != "s" || t.RevokedAt != "" {
		return "", false
	}
	exp, err := time.Parse(time.RFC3339, t.ExpiresAt)
	if err != nil || time.Now().After(exp) {
		return "", false
	}
	return t.UserID, true
}

func randomAlphaNum(n int) string {
	b := make([]byte, n)
	if _, err := cryptorand.Read(b); err != nil {
		return ""
	}
	const chars = "0123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = chars[int(v)%len(chars)]
	}
	return string(out)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := cryptorand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func randomInt(n int) int { return rand.IntN(n) }
