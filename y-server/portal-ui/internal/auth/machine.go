package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

// MachineGuard protects client-facing APIs (bootstrap / files / assets) with a
// machine-level credential: either an nbp_e_ token of kind "machine" or an HMAC
// signature over (action, machine_id, ts) using the shared server secret.
// strict mode rejects anonymous requests; compat mode keeps legacy callers working
// while always validating credentials that ARE presented.
func (m *Manager) MachineGuard(secret string, action func(*http.Request) string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		machineID := firstNonEmpty(r.Header.Get("X-NB-Machine-ID"), r.URL.Query().Get("machine_id"))
		ts := firstNonEmpty(r.Header.Get("X-NB-Timestamp"), r.URL.Query().Get("ts"))
		sig := firstNonEmpty(r.Header.Get("X-NB-Signature"), r.URL.Query().Get("sig"))
		tok := m.bearer(r)

		if tok != "" {
			id := m.Verify(tok)
			if id == nil || id.Prefix != PrefixEnd || id.Kind != "machine" {
				deny(w, http.StatusUnauthorized, "机器令牌无效或类型不匹配")
				return
			}
			if machineID != "" && machineID != id.Subject {
				deny(w, http.StatusForbidden, "机器身份与令牌不一致")
				return
			}
			id.IP = clientIP(r)
			next(w, r.WithContext(contextWithIdentity(r, id)))
			return
		}
		if sig != "" {
			if !authkit.VerifyMachineSign(secret, action(r), machineID, ts, sig) {
				deny(w, http.StatusUnauthorized, "机器签名无效或已过期")
				return
			}
			next(w, r)
			return
		}
		if m.mode == "strict" {
			deny(w, http.StatusUnauthorized, "缺少机器访问令牌或签名")
			return
		}
		next(w, r)
	}
}

// HandleMachineToken issues a short-lived machine end_token after verifying the
// machine HMAC signature. Clients can then use Authorization: Bearer <token>.
func (m *Manager) HandleMachineToken(secret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MachineID string `json:"machine_id"`
			TS        string `json:"ts"`
			Sig       string `json:"sig"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(&req); err != nil {
			deny(w, 400, "请求格式错误")
			return
		}
		if !authkit.VerifyMachineSign(secret, "machine-token", req.MachineID, req.TS, req.Sig) {
			m.st.Audit(req.MachineID, "", "machine.token", "fail", m.storeID, "", clientIP(r), `{"error":"invalid signature"}`)
			deny(w, 401, "机器签名无效或已过期")
			return
		}
		tok, exp, err := m.IssueEnd(req.MachineID, "machine", m.storeID, 24*time.Hour)
		if err != nil {
			deny(w, 500, err.Error())
			return
		}
		m.st.Audit(req.MachineID, "", "machine.token", "ok", m.storeID, "", clientIP(r), "{}")
		httpx.WriteJSON(w, 200, map[string]any{
			"end_token": tok, "end_id": req.MachineID, "kind": "machine",
			"store_id": m.storeID, "expires_at": exp.Format(time.RFC3339), "ttl": 86400,
		})
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
