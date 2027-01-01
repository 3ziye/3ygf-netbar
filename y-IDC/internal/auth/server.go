package auth

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
	"y-IDC/internal/store"
	"y-IDC/protocol"
)

// handleEnroll: a store claims a one-time registration code and sends the
// proof of its freshly generated 32B server_secret. IDC stores SHA256(secret)
// (which doubles as the HMAC key) and returns the authoritative server_id.
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code         string `json:"code"`
		ServerID     string `json:"server_id"`
		Name         string `json:"name"`
		Version      string `json:"version"`
		SecretProof  string `json:"secret_proof"` // sha256(secret)
		ServerIDHint string `json:"server_id_hint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
		return
	}
	// Normalize code: strip spaces/dashes, uppercase.
	code := normalizeCode(req.Code)
	ec, err := s.st.EnrollCode(authkit.Hash(code))
	if err != nil || ec == nil || ec.UsedAt != "" {
		httpx.WriteJSON(w, 401, map[string]any{"error": "注册码无效或已使用"})
		return
	}
	exp, _ := time.Parse(time.RFC3339, ec.ExpiresAt)
	if time.Now().After(exp) {
		httpx.WriteJSON(w, 401, map[string]any{"error": "注册码已过期"})
		return
	}
	if req.SecretProof == "" || len(req.SecretProof) != 64 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "secret_proof 必填"})
		return
	}
	serverID := ec.ServerID
	if serverID == "" {
		serverID = req.ServerID
	}
	if serverID == "" {
		serverID = req.ServerIDHint
	}
	if serverID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "缺少 server_id"})
		return
	}
	// Persist the store and its secret hash.
	ec.UsedAt = time.Now().Format(time.RFC3339)
	_ = s.st.SaveEnrollCode(*ec)
	_ = s.st.SaveServerSecretHash(serverID, req.SecretProof)
	sv, _ := s.st.GetServer(serverID)
	if sv == nil {
		sv = &protocol.ServerRecord{ServerID: serverID}
	}
	sv.Name = req.Name
	sv.Version = req.Version
	sv.Online = false
	_ = s.st.SaveServer(*sv)
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "server_id": serverID})
}

// handleCreateEnrollRequest: an unbound portal asks IDC to open a scan request.
// It sends rid + sha256(rid_secret); the super's phone later approves it and the
// portal polls with the proof to collect the one-time code.
func (s *Server) handleCreateEnrollRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RID       string `json:"rid"`
		ProofHash string `json:"proof_hash"`
		Name      string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RID == "" || req.ProofHash == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "rid 与 proof_hash 必填"})
		return
	}
	if len(req.ProofHash) != 64 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "proof_hash 非法"})
		return
	}
	_ = s.st.SaveEnrollRequest(store.EnrollRequest{
		RID: req.RID, ProofHash: req.ProofHash, Status: "pending", StoreName: req.Name,
		CreatedAt: time.Now().Format(time.RFC3339),
		ExpiresAt: time.Now().Add(10 * time.Minute).Format(time.RFC3339),
	})
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "rid": req.RID})
}

// handleEnrollPoll: a (still unbound) portal polls with its rid proof to learn
// whether a super has approved the scan and to collect the one-time code.
func (s *Server) handleEnrollPoll(w http.ResponseWriter, r *http.Request) {
	rid := r.URL.Query().Get("rid")
	proof := r.Header.Get("X-NB-Proof")
	if rid == "" || proof == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "rid 与 X-NB-Proof 必填"})
		return
	}
	req, err := s.st.EnrollRequest(rid)
	if err != nil || req == nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": "绑定请求不存在"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.ProofHash), []byte(proof)) != 1 {
		httpx.WriteJSON(w, 401, map[string]any{"error": "proof 错误"})
		return
	}
	if req.Status == "approved" && req.Code != "" {
		// One-time: clear the code after it is handed out.
		code := req.Code
		req.Code = ""
		_ = s.st.SaveEnrollRequest(*req)
		httpx.WriteJSON(w, 200, map[string]any{"status": "approved", "code": code, "server_id": req.ServerID})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"status": req.Status})
}

// handleEnrollApprove: IDC super approves a pending enroll request and creates
// a one-time registration code bound to a server_id.
func (s *Server) handleEnrollApprove(w http.ResponseWriter, r *http.Request) {
	rid := r.PathValue("rid")
	var req struct {
		ServerID string `json:"server_id"`
		AdminID  string `json:"admin_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "server_id 必填"})
		return
	}
	er, err := s.st.EnrollRequest(rid)
	if err != nil || er == nil {
		httpx.WriteJSON(w, 404, map[string]any{"error": "绑定请求不存在"})
		return
	}
	if er.Status == "approved" {
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "already": true})
		return
	}
	code := randomAlphaNum(8)
	_ = s.st.SaveEnrollCode(store.EnrollCode{
		CodeHash: authkit.Hash(code), ServerID: req.ServerID,
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	})
	er.Status = "approved"
	er.ServerID = req.ServerID
	er.Code = code
	_ = s.st.SaveEnrollRequest(*er)
	logEnroll(req.AdminID, rid, req.ServerID)
	httpx.WriteJSON(w, 200, map[string]any{"ok": true, "code": code, "server_id": req.ServerID})
}

func (s *Server) handleListEnrollRequests(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.EnrollRequests()
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"requests": list})
}

// handleServerLogin: HMAC login replaces the plaintext secret. Accepts both the
// new fields (ts/nonce/sig) and, in compat mode, the legacy {secret} field.
func (s *Server) handleServerLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServerID  string `json:"server_id"`
		Name      string `json:"name"`
		Version   string `json:"version"`
		Secret    string `json:"secret"`  // legacy compat
		TS        string `json:"ts"`
		Nonce     string `json:"nonce"`
		Sig       string `json:"sig"`
		MachineN  int    `json:"machine_n"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "server_id 必填"})
		return
	}
	// HMAC key is SHA256(raw secret); the legacy plaintext path compares the raw secret.
	hmacKey, known := s.storeSecret(req.ServerID)
	if !known && !s.demo {
		httpx.WriteJSON(w, 401, map[string]any{"error": "未登记的服务端，请先绑定"})
		return
	}
	rawSecret, configured := s.secrets[req.ServerID]
	// HMAC path: verify sig over "login\n<server_id>\n<ts>\n<nonce>".
	if req.Sig != "" {
		ts, err := strconv.ParseInt(req.TS, 10, 64)
		if err != nil || time.Now().Unix()-ts > 300 || ts-time.Now().Unix() > 300 {
			httpx.WriteJSON(w, 401, map[string]any{"error": "时间戳超出范围"})
			return
		}
		if req.Nonce == "" {
			httpx.WriteJSON(w, 401, map[string]any{"error": "缺少 nonce"})
			return
		}
		key := hmacKey
		if !known {
			key = authkit.Hash(req.Secret) // demo: secret carried in request
		}
		msg := "login\n" + req.ServerID + "\n" + req.TS + "\n" + req.Nonce
		if subtle.ConstantTimeCompare([]byte(authkit.Sign(key, msg)), []byte(req.Sig)) != 1 {
			httpx.WriteJSON(w, 401, map[string]any{"error": "签名错误"})
			return
		}
		// nonce dedup
		fresh, err := s.st.MarkNonce(req.Nonce)
		if err != nil || !fresh {
			httpx.WriteJSON(w, 401, map[string]any{"error": "nonce 重复"})
			return
		}
	} else {
		// Legacy compat: plaintext secret match against configured raw secret.
		if !configured || subtle.ConstantTimeCompare([]byte(rawSecret), []byte(req.Secret)) != 1 {
			httpx.WriteJSON(w, 401, map[string]any{"error": "密钥错误"})
			return
		}
	}
	tok, exp, err := s.issueStore(req.ServerID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	sv, _ := s.st.GetServer(req.ServerID)
	if sv == nil {
		sv = &protocol.ServerRecord{ServerID: req.ServerID}
	}
	sv.Version = req.Version
	if req.Name != "" {
		sv.Name = req.Name
	}
	sv.Online = true
	sv.LastLogin = time.Now().UTC().Format(time.RFC3339)
	if req.MachineN > 0 {
		sv.MachineN = req.MachineN
	}
	_ = s.st.SaveServer(*sv)
	httpx.WriteJSON(w, 200, map[string]any{
		"ok": true, "token": tok, "server_id": req.ServerID,
		"expires_at": exp.Format(time.RFC3339), "channel_url": "/api/server/channel", "heartbeat_s": 15,
	})
}

// handleQRRedeem: the mini-program scanned a store QR and wants info/approve.
// It relays through the channel to the target portal and returns its reply.
func (s *Server) handleQRRedeem(w http.ResponseWriter, r *http.Request) {
	userID := userFrom(r)
	var req struct {
		ServerID string `json:"server_id"`
		Ticket   string `json:"ticket"`
		Action   string `json:"action"` // "info" | "approve"
		Confirm  bool   `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ServerID == "" || req.Ticket == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "server_id 与 ticket 必填"})
		return
	}
	if req.Action == "" {
		req.Action = "info"
	}
	secret, _ := s.storeSecret(req.ServerID)
	action := "qr.lookup"
	if req.Action == "approve" {
		action = "qr.approve"
	}
	reply, got := s.hub.send(req.ServerID, action, map[string]any{
		"ticket": req.Ticket, "user_id": userID, "confirm": req.Confirm,
	}, secret, 10*time.Second)
	if !got {
		httpx.WriteJSON(w, 504, map[string]any{"error": reply.Error})
		return
	}
	if !reply.OK {
		httpx.WriteJSON(w, 403, map[string]any{"ok": false, "error": reply.Error})
		return
	}
	httpx.WriteJSON(w, 200, reply.Data)
}

// mobileActions is the IDC-side relay whitelist. Role/confirm/idempotency are
// enforced by portal-ui on every call (see PORTAL-AUTH.md §3.5); the IDC only
// forwards the envelope and never exposes store URLs.
var mobileActions = map[string]bool{
	"member.balance": true, "member.recharge": true, "session.status": true,
	"session.renew": true, "order.create": true, "order.pay": true,
	// 读内容（manager/cashier）
	"store.overview": true, "machines.list": true, "sessions.list": true,
	"events.list": true, "updates.status": true, "patches.status": true,
	"commands.list": true, "command.status": true,
	// 控制动作（manager/cashier，confirm=true）
	"command.lock": true, "command.unlock": true, "command.logoff": true,
	"command.reboot": true, "command.shutdown": true, "command.broadcast": true,
	"command.reset_session": true,
}

// handleStoreAction relays a whitelisted mobile action to the target portal via
// the signed channel. Body may be either {params:{...}} or flat fields; both
// request_id (idempotency key) and confirm (double confirmation) are forwarded.
func (s *Server) handleStoreAction(w http.ResponseWriter, r *http.Request) {
	userID := userFrom(r)
	serverID := r.PathValue("server")
	action := r.PathValue("action")
	if !mobileActions[action] {
		httpx.WriteJSON(w, 400, map[string]any{"error": "不支持的操作"})
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body == nil {
		body = map[string]any{}
	}
	params, _ := body["params"].(map[string]any)
	if params == nil {
		params = body
	}
	requestID, _ := body["request_id"].(string)
	if requestID == "" {
		requestID, _ = params["request_id"].(string)
	}
	confirm, _ := body["confirm"].(bool)
	if !confirm {
		confirm, _ = params["confirm"].(bool)
	}
	secret, _ := s.storeSecret(serverID)
	reply, got := s.hub.send(serverID, "mobile.call", map[string]any{
		"action": action, "user_id": userID, "params": params,
		"request_id": requestID, "confirm": confirm,
	}, secret, 15*time.Second)
	if !got {
		httpx.WriteJSON(w, 504, map[string]any{"error": reply.Error})
		return
	}
	httpx.WriteJSON(w, 200, reply)
}

func logEnroll(adminID, rid, serverID string) {
	// Structured log line; audit persistence is handled by the IDC admin layer.
	println("[auth] enroll approved admin=" + adminID + " rid=" + rid + " server=" + serverID)
}

func normalizeCode(code string) string {
	out := []byte{}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c == ' ' || c == '-' {
			continue
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}
