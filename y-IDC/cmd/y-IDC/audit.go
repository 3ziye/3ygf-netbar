package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

// auditOp appends one structured operation log entry to <data>/ops-audit.jsonl.
func auditOp(actor, action, target, status, ip string) {
	if dataDir == "" {
		return
	}
	entry := map[string]any{
		"ts": time.Now().UTC().Format(time.RFC3339),
		"actor": actor, "action": action, "target": target,
		"status": status, "ip": ip,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dataDir, "ops-audit.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// withAdminOrSigned accepts either an admin session token or an HMAC machine
// signature created with any configured server secret. Used for /assets/* so
// browsers can fetch images through signed URLs without exposing admin tokens.
func withAdminOrSigned(action func(*http.Request) string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := firstNonEmpty(r.Header.Get("X-Admin-Token"), r.URL.Query().Get("token"))
		if st != nil && st.SessionValid(token) {
			next(w, r)
			return
		}
		machineID := firstNonEmpty(r.Header.Get("X-NB-Machine-ID"), r.URL.Query().Get("machine_id"))
		ts := firstNonEmpty(r.Header.Get("X-NB-Timestamp"), r.URL.Query().Get("ts"))
		sig := firstNonEmpty(r.Header.Get("X-NB-Signature"), r.URL.Query().Get("sig"))
		valid := false
		for _, secret := range serverSecrets {
			if authkit.VerifyMachineSign(secret, action(r), machineID, ts, sig) {
				valid = true
				break
			}
		}
		if !valid {
			auditOp(machineID, action(r), r.URL.Path, "deny", r.RemoteAddr)
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或签名无效"})
			return
		}
		next(w, r)
	}
}

func handleOpsAudit(w http.ResponseWriter, r *http.Request) {
	if dataDir == "" {
		httpx.WriteJSON(w, 200, map[string]any{"entries": []any{}})
		return
	}
	f, err := os.Open(filepath.Join(dataDir, "ops-audit.jsonl"))
	if err != nil {
		httpx.WriteJSON(w, 200, map[string]any{"entries": []any{}})
		return
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	entries := make([]map[string]any, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		var e map[string]any
		if json.Unmarshal([]byte(lines[i]), &e) == nil {
			entries = append(entries, e)
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"entries": entries})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
