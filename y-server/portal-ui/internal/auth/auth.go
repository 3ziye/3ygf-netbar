// Package auth is portal-ui's identity core: opaque tokens (SHA-256 stored),
// single-table grants, end/user login and the shared QR ticket state machine.
// See docs/PORTAL-AUTH.md for the design.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
	"portal-ui/internal/store"
)

const (
	PrefixUser = "nbp_u_"
	PrefixEnd  = "nbp_e_"
	PrefixQR   = "nbp_q_"
)

// Role rank: higher includes lower. guest is represented by no token at all.
var roleRank = map[string]int{"customer": 1, "cashier": 2, "manager": 3, "super": 4}

type Identity struct {
	Subject string         // user_id (nbp_u_) or end_id (nbp_e_)
	Prefix  string         // nbp_u_ | nbp_e_
	Role    string         // user role, empty for ends
	StoreID string         // bound store
	Kind    string         // end kind (nbp_e_)
	Bind    map[string]any // customer: machine_id + session_id
	IP      string
}

type ctxKey struct{}

// FromContext returns the authenticated identity set by Require.
func FromContext(r *http.Request) *Identity {
	v, _ := r.Context().Value(ctxKey{}).(*Identity)
	return v
}

// Manager owns token state. Tokens are verified from an in-memory cache (30s)
// backed by the DB so revocation and role changes take effect quickly.
type Manager struct {
	st      *store.Store
	storeID string
	mode    string // compat | strict
	qrBase  string // public base URL for QR payloads; empty = derive from request Host

	mu    sync.RWMutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	id     *Identity
	expiry time.Time
}

func New(st *store.Store, storeID, mode string) *Manager {
	if mode != "strict" {
		mode = "compat"
	}
	return &Manager{st: st, storeID: storeID, mode: mode, cache: map[string]cacheEntry{}}
}

func (m *Manager) Mode() string { return m.mode }

func (m *Manager) StoreID() string { return m.storeID }

// SetQRBase sets the public base URL embedded in QR payloads. Empty means the
// payload is derived from the incoming request Host (works for LAN demos).
func (m *Manager) SetQRBase(base string) { m.qrBase = strings.TrimRight(base, "/") }

// IssueUser creates a nbp_u_ token for a person. bind is merged into the token's
// binding (customer uses machine_id + session_id).
func (m *Manager) IssueUser(userID, role, storeID, account string, bind map[string]any, ttl time.Duration) (string, time.Time, error) {
	plain, hash, err := authkit.NewToken(PrefixUser)
	if err != nil {
		return "", time.Time{}, err
	}
	bindJSON, _ := json.Marshal(bind)
	exp := time.Now().Add(ttl)
	rec := store.TokenRecord{
		Hash: hash, Prefix: PrefixUser, SubjectID: userID, Role: role,
		StoreID: storeID, BindJSON: string(bindJSON), ExpiresAt: exp,
	}
	if err := m.st.SaveToken(rec); err != nil {
		return "", time.Time{}, err
	}
	m.setCache(hash, &Identity{
		Subject: userID, Prefix: PrefixUser, Role: role, StoreID: storeID, Bind: bind,
	}, exp)
	return plain, exp, nil
}

// IssueEnd creates a nbp_e_ token for a machine/other end.
func (m *Manager) IssueEnd(endID, kind, storeID string, ttl time.Duration) (string, time.Time, error) {
	plain, hash, err := authkit.NewToken(PrefixEnd)
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().Add(ttl)
	rec := store.TokenRecord{
		Hash: hash, Prefix: PrefixEnd, SubjectID: endID, StoreID: storeID,
		ExpiresAt: exp,
	}
	if err := m.st.SaveToken(rec); err != nil {
		return "", time.Time{}, err
	}
	m.setCache(hash, &Identity{
		Subject: endID, Prefix: PrefixEnd, Kind: kind, StoreID: storeID,
	}, exp)
	return plain, exp, nil
}

// Verify resolves a token to an identity. It returns nil for missing/expired/revoked tokens.
func (m *Manager) Verify(token string) *Identity {
	if token == "" {
		return nil
	}
	hash := authkit.Hash(token)
	if id := m.getCache(hash); id != nil {
		return id
	}
	rec, err := m.st.Token(hash)
	if err != nil || rec == nil || rec.RevokedAt != "" || time.Now().After(rec.ExpiresAt) {
		return nil
	}
	bind := map[string]any{}
	_ = json.Unmarshal([]byte(rec.BindJSON), &bind)
	id := &Identity{
		Subject: rec.SubjectID, Prefix: rec.Prefix, Role: rec.Role,
		StoreID: rec.StoreID, Bind: bind,
	}
	if rec.Prefix == PrefixEnd {
		if e, err := m.st.End(rec.SubjectID); err == nil && e != nil {
			id.Kind = e.Kind
		}
	}
	m.setCache(hash, id, rec.ExpiresAt)
	return id
}

// Revoke invalidates a token immediately (DB + cache).
func (m *Manager) Revoke(token string) error {
	hash := authkit.Hash(token)
	if err := m.st.RevokeToken(hash); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.cache, hash)
	m.mu.Unlock()
	return nil
}

// RevokeUser invalidates all user tokens for a (user, store) — role change / leave.
func (m *Manager) RevokeUser(userID, storeID string) error {
	if err := m.st.RevokeUserTokens(userID, storeID); err != nil {
		return err
	}
	// Drop cached user tokens for this subject on next verify (cheap: clear all user entries).
	m.mu.Lock()
	for h, e := range m.cache {
		if e.id != nil && e.id.Prefix == PrefixUser && e.id.Subject == userID && e.id.StoreID == storeID {
			delete(m.cache, h)
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) getCache(hash string) *Identity {
	m.mu.RLock()
	e, ok := m.cache[hash]
	m.mu.RUnlock()
	if !ok || time.Now().After(e.expiry) {
		return nil
	}
	return e.id
}

func (m *Manager) setCache(hash string, id *Identity, expiry time.Time) {
	// Cap cache lifetime to 30s so DB revocation/role changes surface quickly.
	until := expiry
	if d := time.Now().Add(30 * time.Second); d.Before(until) {
		until = d
	}
	m.mu.Lock()
	m.cache[hash] = cacheEntry{id: id, expiry: until}
	m.mu.Unlock()
}

// bearer extracts the token from Authorization: Bearer, or the compat header.
func (m *Manager) bearer(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if m.mode == "compat" {
		return r.Header.Get("X-NetBar-Token")
	}
	return ""
}

// Require builds middleware that enforces a minimum user role OR an end kind.
// Pass minRole="" and kinds to restrict to ends; pass kinds=nil for users only.
// In compat mode a request without a token is allowed through anonymously so
// legacy callers keep working; a token that IS present is always validated.
func (m *Manager) Require(minRole string, kinds ...string) func(http.HandlerFunc) http.HandlerFunc {
	needRole := roleRank[minRole]
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			tok := m.bearer(r)
			if tok == "" {
				if m.mode == "strict" {
					deny(w, 401, "缺少访问令牌")
					return
				}
				next(w, r) // compat: legacy anonymous caller
				return
			}
			id := m.Verify(tok)
			if id == nil {
				deny(w, 401, "令牌无效或已过期")
				return
			}
			id.IP = clientIP(r)
			if len(kinds) > 0 {
				if id.Prefix != PrefixEnd || !contains(kinds, id.Kind) {
					deny(w, 403, "端点类型不允许")
					return
				}
			} else if id.Prefix != PrefixUser {
				deny(w, 403, "需要用户令牌")
				return
			} else if roleRank[id.Role] < needRole {
				deny(w, 403, "角色权限不足")
				return
			}
			if id.StoreID != "" && m.storeID != "" && id.StoreID != m.storeID {
				deny(w, 403, "令牌门店不匹配")
				return
			}
			ctx := context.WithValue(r.Context(), ctxKey{}, id)
			next(w, r.WithContext(ctx))
		}
	}
}

// RequireAny accepts either a valid token (any type) or, in compat mode, an
// anonymous caller. Used for endpoints that behave differently by role.
func (m *Manager) RequireAny(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := m.bearer(r)
		if tok == "" {
			if m.mode == "strict" {
				deny(w, 401, "缺少访问令牌")
				return
			}
			next(w, r)
			return
		}
		id := m.Verify(tok)
		if id == nil {
			deny(w, 401, "令牌无效或已过期")
			return
		}
		id.IP = clientIP(r)
		ctx := context.WithValue(r.Context(), ctxKey{}, id)
		next(w, r.WithContext(ctx))
	}
}

// EndLogin verifies `sig = HMAC(SHA256(end_secret), "end-login\n"+end_id+"\n"+ts)`.
// The end's stored secret_hash doubles as the HMAC key, so the raw secret is
// never persisted or transmitted.
func (m *Manager) EndLogin(endID, ts, sig string) (string, time.Time, error) {
	e, err := m.st.End(endID)
	if err != nil {
		return "", time.Time{}, err
	}
	if e == nil || !e.Enabled {
		return "", time.Time{}, errors.New("端点未登记或已禁用")
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Now().Unix()-unix > 300 || unix-time.Now().Unix() > 300 {
		return "", time.Time{}, errors.New("时间戳超出允许范围")
	}
	msg := "end-login\n" + endID + "\n" + ts
	if subtle.ConstantTimeCompare([]byte(authkit.Sign(e.SecretHash, msg)), []byte(sig)) != 1 {
		return "", time.Time{}, errors.New("签名无效")
	}
	return m.IssueEnd(e.EndID, e.Kind, m.storeID, 24*time.Hour)
}

func contextWithIdentity(r *http.Request, id *Identity) context.Context {
	return context.WithValue(r.Context(), ctxKey{}, id)
}

func deny(w http.ResponseWriter, code int, msg string) {
	httpx.WriteJSON(w, code, map[string]any{"error": msg})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	ip := r.RemoteAddr
	if i := strings.LastIndex(ip, ":"); i >= 0 {
		ip = ip[:i]
	}
	return ip
}
