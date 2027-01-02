package auth

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"netbar-common/authkit"
	"netbar-common/httpx"
	"portal-ui/internal/store"
)

// Register mounts all /api/auth/* endpoints on mux.
func (m *Manager) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/end/login", m.handleEndLogin)
	mux.HandleFunc("POST /api/auth/user/login", m.handleUserLogin)
	mux.HandleFunc("GET /api/auth/me", m.RequireAny(m.handleMe))
	mux.HandleFunc("POST /api/auth/logout", m.RequireAny(m.handleLogout))
	mux.HandleFunc("POST /api/auth/refresh", m.RequireAny(m.handleRefresh))

	mux.HandleFunc("POST /api/auth/qr/challenges", m.Require("", "machine", "cashier", "board")(m.handleQRCreate))
	mux.HandleFunc("GET /api/auth/qr/challenges/{ticket}", m.Require("", "machine", "cashier", "board")(m.handleQRPoll))
	// Console-created QR (staff_login / store_enroll) may be anonymous (no token yet).
	mux.HandleFunc("POST /api/auth/qr/console", m.handleQRCreate)
	// info/approve use distinct first segments so ServeMux does not conflict with
	// /qr/challenges/{ticket} (both would otherwise match /qr/challenges/info).
	mux.HandleFunc("GET /api/auth/qr/info/{ticket}", m.handleQRInfo)
	mux.HandleFunc("POST /api/auth/qr/approve/{ticket}", m.handleQRApprove)
	// PNG image of the payload so any screen can render it with a plain <img>.
	mux.HandleFunc("GET /api/auth/qr/png", m.handleQRPng)

	// End/grant provisioning (manager only; compat mode keeps them open for setup).
	mux.HandleFunc("POST /api/auth/ends", m.Require("manager")(m.handleUpsertEnd))
	mux.HandleFunc("GET /api/auth/ends", m.Require("manager")(m.handleListEnds))
	mux.HandleFunc("POST /api/auth/grants", m.Require("manager")(m.handleUpsertGrant))
	mux.HandleFunc("GET /api/auth/grants", m.Require("manager")(m.handleListGrants))
	mux.HandleFunc("DELETE /api/auth/grants", m.Require("manager")(m.handleDeleteGrant))
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(dst)
}

func (m *Manager) handleEndLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EndID string `json:"end_id"`
		TS    string `json:"ts"`
		Sig   string `json:"sig"`
	}
	if err := decode(r, &req); err != nil {
		deny(w, 400, "请求格式错误")
		return
	}
	tok, exp, err := m.EndLogin(req.EndID, req.TS, req.Sig)
	if err != nil {
		m.st.Audit(req.EndID, "", "end.login", "fail", m.storeID, "", clientIP(r), `{"error":"`+err.Error()+`"}`)
		deny(w, 401, err.Error())
		return
	}
	e, _ := m.st.End(req.EndID)
	kind := ""
	if e != nil {
		kind = e.Kind
	}
	m.st.Audit(req.EndID, "", "end.login", "ok", m.storeID, "", clientIP(r), "{}")
	httpx.WriteJSON(w, 200, map[string]any{
		"end_token": tok, "end_id": req.EndID, "kind": kind,
		"store_id": m.storeID, "expires_at": exp.Format(time.RFC3339), "ttl": 86400,
	})
}

func (m *Manager) handleUserLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account  string `json:"account"` // phone / member no / staff username
		Password string `json:"password"`
		StoreID  string `json:"store_id"`
	}
	if err := decode(r, &req); err != nil {
		deny(w, 400, "请求格式错误")
		return
	}
	storeID := req.StoreID
	if storeID == "" {
		storeID = m.storeID
	}
	// Resolve user_id: phone → derived; otherwise treat account as user_id directly
	// (covers the mini-program case where IDC already derived it from the phone).
	userID := authkit.UserID(req.Account)
	g, err := m.st.Grant(userID, storeID)
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	if g == nil {
		// Try account-as-user_id (e.g. u_xxx from IDC) before giving up.
		if strings.HasPrefix(req.Account, "u_") {
			userID = req.Account
			g, _ = m.st.Grant(userID, storeID)
		}
	}
	if g == nil {
		m.st.Audit(userID, "", "user.login", "no_grant", storeID, "", clientIP(r), "{}")
		httpx.WriteJSON(w, 403, map[string]any{"error": "该账号在本店未开通，请联系店长或绑定会员", "code": "no_grant"})
		return
	}
	// Verify password: staff and customers both use local auth_passwords (member wallet lives in cashierd).
	hash, _, _ := m.st.Password(userID)
	if hash != "" {
		// password hash format: "iterations$salt$digest" (PBKDF2-HMAC-SHA256 hex).
		if !verifyPassword(hash, req.Password) {
			m.st.Audit(userID, g.Role, "user.login", "bad_pw", storeID, "", clientIP(r), "{}")
			deny(w, 401, "密码错误")
			return
		}
	} else if req.Password == "" && !m.allowPasswordless(g.Role) {
		deny(w, 401, "需要密码")
		return
	}
	ttl := 8 * time.Hour
	bind := map[string]any{}
	if g.Role == "customer" {
		ttl = time.Hour // narrowed when a seat session is bound during seat login
		bind["account"] = g.Account
	}
	tok, exp, err := m.IssueUser(userID, g.Role, storeID, g.Account, bind, ttl)
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	m.st.Audit(userID, g.Role, "user.login", "ok", storeID, "", clientIP(r), "{}")
	httpx.WriteJSON(w, 200, map[string]any{
		"user_token": tok, "user_id": userID, "role": g.Role, "store_id": storeID,
		"account": g.Account, "expires_at": exp.Format(time.RFC3339),
	})
}

func (m *Manager) allowPasswordless(role string) bool {
	// guest/customer binding via QR can be approved without a local password;
	// staff/manager must have a local password configured.
	return role == "customer"
}

func (m *Manager) handleMe(w http.ResponseWriter, r *http.Request) {
	id := FromContext(r)
	if id == nil {
		httpx.WriteJSON(w, 200, map[string]any{"authenticated": false, "mode": m.mode})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"authenticated": true, "user_id": id.Subject, "prefix": id.Prefix,
		"role": id.Role, "kind": id.Kind, "store_id": id.StoreID, "bind": id.Bind,
	})
}

func (m *Manager) handleLogout(w http.ResponseWriter, r *http.Request) {
	tok := m.bearer(r)
	if tok != "" {
		_ = m.Revoke(tok)
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// handleRefresh re-issues a token of the same kind for the same subject.
func (m *Manager) handleRefresh(w http.ResponseWriter, r *http.Request) {
	id := FromContext(r)
	if id == nil {
		deny(w, 401, "令牌无效")
		return
	}
	tok := m.bearer(r)
	rec, _ := m.st.Token(authkit.Hash(tok))
	if rec == nil || rec.RevokedAt != "" {
		deny(w, 401, "令牌无效")
		return
	}
	var plain string
	var exp time.Time
	var err error
	if id.Prefix == PrefixEnd {
		plain, exp, err = m.IssueEnd(id.Subject, id.Kind, id.StoreID, 24*time.Hour)
	} else {
		ttl := 8 * time.Hour
		if id.Role == "customer" {
			ttl = time.Hour
		}
		plain, exp, err = m.IssueUser(id.Subject, id.Role, id.StoreID, "", id.Bind, ttl)
	}
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	_ = m.Revoke(tok)
	httpx.WriteJSON(w, 200, map[string]any{"token": plain, "expires_at": exp.Format(time.RFC3339)})
}

// ===== QR challenges =====

const qrTTL = 120 * time.Second

func (m *Manager) handleQRCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scene  string `json:"scene"`
		EndRef string `json:"end_ref"`
	}
	if err := decode(r, &req); err != nil {
		deny(w, 400, "请求格式错误")
		return
	}
	if !validScene(req.Scene) {
		deny(w, 400, "未知的场景")
		return
	}
	// Console-created tickets have no token: only staff_login / store_enroll allowed.
	if FromContext(r) == nil && req.Scene != "staff_login" && req.Scene != "store_enroll" && req.Scene != "mobile_entry" {
		deny(w, 401, "需要端点令牌")
		return
	}
	ref := req.EndRef
	if ref == "" {
		ref = "console"
	}
	// One live ticket per end_ref.
	_ = m.st.ExpireActiveQR(ref)
	ticket, hash, err := authkit.NewToken(PrefixQR)
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	now := time.Now()
	c := store.QRChallenge{
		TicketHash: hash, Scene: req.Scene, EndRef: ref, State: "pending",
		StoreID: m.storeID, CreatedAt: now.Format(time.RFC3339),
		ExpiresAt: now.Add(qrTTL).Format(time.RFC3339),
	}
	if err := m.st.SaveQR(c); err != nil {
		deny(w, 500, err.Error())
		return
	}
	// Payload points at a real, scannable URL: the phone opens the shared login
	// page with scene+ticket. Base is configurable (-qr-base) for public HTTPS;
	// when empty it follows the request Host so LAN demos work out of the box.
	payload := m.qrPayload(r, m.storeID, req.Scene, ticket)
	httpx.WriteJSON(w, 200, map[string]any{
		"ticket": ticket, "scene": req.Scene, "qr_payload": payload,
		"qr_image": "/api/auth/qr/png?ticket=" + url.QueryEscape(ticket),
		"expires_at": c.ExpiresAt, "poll_interval_ms": 2000,
	})
}

// qrPayload builds the URL a phone opens after scanning. It is a normal
// http(s) URL so both 微信扫一扫 and the mini-program's 扫普通链接二维码 work.
func (m *Manager) qrPayload(r *http.Request, storeID, scene, ticket string) string {
	base := m.qrBase
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	q := url.Values{}
	q.Set("scene", scene)
	q.Set("ticket", ticket)
	q.Set("store", storeID)
	// /m/scan 是移动端 H5（y-IDC 托管 /m/ 或 portal-ui 的同名兜底页）的扫码确认页；
	// portal-ui 同时保留 /qrlogin 旧路径，两者读取同一组 query 参数。
	return base + "/m/scan?" + q.Encode()
}

// handleQRPng renders the ticket's payload as a PNG so any端 can display a QR
// with a plain <img src>. No frontend QR library is needed.
func (m *Manager) handleQRPng(w http.ResponseWriter, r *http.Request) {
	ticket := r.URL.Query().Get("ticket")
	c, err := m.st.QR(authkit.Hash(ticket))
	if err != nil || c == nil {
		deny(w, 404, "票据不存在")
		return
	}
	png, err := qrcode.Encode(m.qrPayload(r, c.StoreID, c.Scene, ticket), qrcode.Medium, 256)
	if err != nil {
		deny(w, 500, "二维码生成失败")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-QR-Scene", c.Scene)
	_, _ = w.Write(png)
}

func (m *Manager) handleQRPoll(w http.ResponseWriter, r *http.Request) {
	ticket := r.PathValue("ticket")
	c, err := m.st.QR(authkit.Hash(ticket))
	if err != nil || c == nil {
		deny(w, 404, "票据不存在")
		return
	}
	res := map[string]any{"status": c.State, "scene": c.Scene}
	// Confirmed identity is useful even for scenes that issue no token (e.g.
	// mobile_entry used by the client idle lock to sign in the seat session).
	if c.State == "approved" && c.UserID != "" {
		res["user_id"] = c.UserID
		// 已绑定会员的顾客附带会员账号，客户端扫码登录/上机按会员账号建会话。
		if g, _ := m.st.Grant(c.UserID, c.StoreID); g != nil && g.Account != "" {
			res["account"] = g.Account
		}
	}
	if c.State == "approved" && c.ResultToken != "" {
		res["token"] = c.ResultToken
		// Consume: clear the plaintext token so it cannot be fetched twice.
		c.ResultToken = ""
		c.State = "consumed"
		c.DoneAt = time.Now().Format(time.RFC3339)
		_ = m.st.UpdateQR(*c)
	}
	httpx.WriteJSON(w, 200, res)
}

func (m *Manager) handleQRInfo(w http.ResponseWriter, r *http.Request) {
	ticket := r.PathValue("ticket")
	c, err := m.st.QR(authkit.Hash(ticket))
	if err != nil || c == nil {
		deny(w, 404, "票据不存在")
		return
	}
	if c.State != "pending" || time.Now().After(parseTime(c.ExpiresAt)) {
		httpx.WriteJSON(w, 200, map[string]any{"status": c.State, "valid": false})
		return
	}
	// Confirmation page shows only non-PII context. The mini-program appends the
	// logged-in user's identity; portal re-checks grants on approve.
	httpx.WriteJSON(w, 200, map[string]any{
		"status": "pending", "valid": true, "scene": c.Scene,
		"store_id": c.StoreID, "end_ref": c.EndRef,
	})
}

func (m *Manager) handleQRApprove(w http.ResponseWriter, r *http.Request) {
	ticket := r.PathValue("ticket")
	var req struct {
		Confirm bool   `json:"confirm"`
		UserID  string `json:"user_id"` // from IDC-relayed mini-program identity
		Account string `json:"account"`
	}
	if err := decode(r, &req); err != nil || !req.Confirm {
		deny(w, 400, "请求无效")
		return
	}
	c, err := m.st.QR(authkit.Hash(ticket))
	if err != nil || c == nil {
		deny(w, 404, "票据不存在")
		return
	}
	if c.State != "pending" || time.Now().After(parseTime(c.ExpiresAt)) {
		httpx.WriteJSON(w, 200, map[string]any{"status": "expired", "ok": false})
		return
	}
	// A direct call must carry an authenticated user token; a relayed call carries
	// user_id in the body (IDC already authenticated the phone). Verify both.
	id := FromContext(r)
	actor := req.UserID
	if id != nil && id.Prefix == PrefixUser {
		actor = id.Subject
	}
	if actor == "" {
		deny(w, 401, "需要已登录的手机身份")
		return
	}
	// Role check per scene, from the single grants table.
	switch c.Scene {
	case "seat_login", "mobile_entry":
		g, _ := m.st.Grant(actor, c.StoreID)
		if g == nil || g.Role != "customer" {
			httpx.WriteJSON(w, 403, map[string]any{"ok": false, "error": "游客不能扫码上机，请先绑定会员"})
			return
		}
	case "staff_login":
		g, _ := m.st.Grant(actor, c.StoreID)
		if g == nil || (g.Role != "manager" && g.Role != "cashier") {
			httpx.WriteJSON(w, 403, map[string]any{"ok": false, "error": "未开通员工权限，请联系店长"})
			return
		}
	}
	// Issue the scene-appropriate token, held in the ticket until the screen polls.
	if c.Scene == "seat_login" || c.Scene == "staff_login" {
		g, _ := m.st.Grant(actor, c.StoreID)
		role := "customer"
		if g != nil {
			role = g.Role
		}
		ttl := 8 * time.Hour
		bind := map[string]any{}
		if c.Scene == "seat_login" {
			ttl = time.Hour
			bind["machine_id"] = c.EndRef
		}
		tok, _, err := m.IssueUser(actor, role, c.StoreID, "", bind, ttl)
		if err != nil {
			deny(w, 500, err.Error())
			return
		}
		c.ResultToken = tok
	}
	c.UserID = actor
	c.State = "approved"
	c.DoneAt = time.Now().Format(time.RFC3339)
	_ = m.st.UpdateQR(*c)
	m.st.Audit(actor, "", "qr.approve:"+c.Scene, "ok", c.StoreID, c.EndRef, clientIP(r), "{}")
	httpx.WriteJSON(w, 200, map[string]any{"status": "approved", "ok": true, "scene": c.Scene})
}

// ===== Provisioning endpoints =====

func (m *Manager) handleUpsertEnd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EndID  string `json:"end_id"`
		Kind   string `json:"kind"`
		Secret string `json:"secret"` // raw secret, one-time; only its hash is stored
	}
	if err := decode(r, &req); err != nil || req.EndID == "" || req.Kind == "" || req.Secret == "" {
		deny(w, 400, "end_id / kind / secret 必填")
		return
	}
	if !validKind(req.Kind) {
		deny(w, 400, "未知的端点类型")
		return
	}
	if err := m.st.UpsertEnd(store.End{
		EndID: req.EndID, Kind: req.Kind, SecretHash: authkit.Hash(req.Secret), Enabled: true,
	}); err != nil {
		deny(w, 500, err.Error())
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "end_id": req.EndID, "kind": req.Kind})
}

func (m *Manager) handleListEnds(w http.ResponseWriter, r *http.Request) {
	ends, err := m.st.Ends()
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	type view struct {
		EndID string `json:"end_id"`
		Kind  string `json:"kind"`
	}
	out := []view{}
	for _, e := range ends {
		out = append(out, view{e.EndID, e.Kind})
	}
	httpx.WriteJSON(w, 200, map[string]any{"ends": out})
}

func (m *Manager) handleUpsertGrant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID  string `json:"user_id"`
		Phone   string `json:"phone"`
		StoreID string `json:"store_id"`
		Role    string `json:"role"`
		Account string `json:"account"`
		Secret  string `json:"secret"` // if set, also set local password
	}
	if err := decode(r, &req); err != nil {
		deny(w, 400, "请求格式错误")
		return
	}
	if req.UserID == "" && req.Phone != "" {
		req.UserID = authkit.UserID(req.Phone)
	}
	if req.UserID == "" || !validRole(req.Role) {
		deny(w, 400, "user_id（或 phone）与合法 role 必填")
		return
	}
	if req.StoreID == "" {
		req.StoreID = m.storeID
	}
	if err := m.st.UpsertGrant(store.Grant{
		UserID: req.UserID, StoreID: req.StoreID, Role: req.Role, Account: req.Account,
	}); err != nil {
		deny(w, 500, err.Error())
		return
	}
	if req.Secret != "" {
		if err := m.st.SetPassword(req.UserID, hashPassword(req.Secret), false); err != nil {
			deny(w, 500, err.Error())
			return
		}
	}
	_ = m.RevokeUser(req.UserID, req.StoreID) // role change takes effect immediately
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "user_id": req.UserID})
}

func (m *Manager) handleListGrants(w http.ResponseWriter, r *http.Request) {
	grants, err := m.st.Grants("")
	if err != nil {
		deny(w, 500, err.Error())
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"grants": grants})
}

func (m *Manager) handleDeleteGrant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID  string `json:"user_id"`
		StoreID string `json:"store_id"`
	}
	if err := decode(r, &req); err != nil || req.UserID == "" {
		deny(w, 400, "user_id 必填")
		return
	}
	if req.StoreID == "" {
		req.StoreID = m.storeID
	}
	_ = m.RevokeUser(req.UserID, req.StoreID)
	if err := m.st.DeleteGrant(req.UserID, req.StoreID); err != nil {
		deny(w, 500, err.Error())
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

func validRole(r string) bool {
	switch r {
	case "manager", "cashier", "customer":
		return true
	}
	return false
}

func validKind(k string) bool {
	switch k {
	case "machine", "cashier", "board", "module", "diskless", "layer3":
		return true
	}
	return false
}

func validScene(s string) bool {
	switch s {
	case "seat_login", "mobile_entry", "staff_login", "store_enroll":
		return true
	}
	return false
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
