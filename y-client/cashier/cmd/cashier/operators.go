package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

const (
	roleViewer  = "viewer"
	roleCashier = "cashier"
	roleAdmin   = "admin"
)

var roleRank = map[string]int{roleViewer: 1, roleCashier: 2, roleAdmin: 3}

type operatorRecord struct {
	Username string `json:"username"`
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
	Role     string `json:"role"`
}

type operatorSession struct {
	Username string
	Role     string
	Expiry   time.Time
}

// operatorStore persists operator accounts (salted SHA-256 hashes) and keeps
// short-lived bearer tokens in memory. It provides role-gated access to the
// front-desk console API.
type operatorStore struct {
	mu       sync.Mutex
	file     string
	ops      map[string]operatorRecord
	sessions map[string]operatorSession
}

func newOperatorStore(file, adminPass string) (*operatorStore, error) {
	s := &operatorStore{
		file:     file,
		ops:      map[string]operatorRecord{},
		sessions: map[string]operatorSession{},
	}
	if data, err := os.ReadFile(file); err == nil {
		var payload struct {
			Operators []operatorRecord `json:"operators"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, fmt.Errorf("解析操作员文件失败: %w", err)
		}
		for _, op := range payload.Operators {
			if op.Username != "" && op.Hash != "" {
				s.ops[op.Username] = op
			}
		}
	}
	if len(s.ops) == 0 {
		salt := authkit.RandomHex(16)
		s.ops["admin"] = operatorRecord{
			Username: "admin", Salt: salt,
			Hash: authkit.Hash(salt + ":" + adminPass), Role: roleAdmin,
		}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	} else if adminPass != "" && adminPass != "admin123" {
		// 存量操作员文件若仍是默认口令，按新配置的 admin-pass / NETBAR_OPERATOR_PASS 升级，
		// 避免启动时口令已改、登录却仍校验旧哈希。
		if op, ok := s.ops["admin"]; ok && op.Role == roleAdmin && op.Hash == authkit.Hash(op.Salt+":admin123") {
			salt := authkit.RandomHex(16)
			op.Salt, op.Hash = salt, authkit.Hash(salt+":"+adminPass)
			s.ops["admin"] = op
			if err := s.saveLocked(); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

func (s *operatorStore) saveLocked() error {
	if s.file == "" {
		return nil
	}
	if dir := filepath.Dir(s.file); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	list := make([]operatorRecord, 0, len(s.ops))
	for _, op := range s.ops {
		list = append(list, op)
	}
	b, err := json.MarshalIndent(map[string]any{"operators": list}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.file, append(b, '\n'), 0o600)
}

func (s *operatorStore) Login(username, password string) (string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	op, ok := s.ops[username]
	if !ok || !authkit.Equal(op.Hash, authkit.Hash(op.Salt+":"+password)) {
		return "", "", false
	}
	token := authkit.RandomHex(24)
	s.sessions[token] = operatorSession{Username: op.Username, Role: op.Role, Expiry: time.Now().Add(12 * time.Hour)}
	return token, op.Role, true
}

func (s *operatorStore) Verify(token string) (operatorSession, bool) {
	if token == "" {
		return operatorSession{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok || time.Now().After(sess.Expiry) {
		delete(s.sessions, token)
		return operatorSession{}, false
	}
	return sess, true
}

func (s *operatorStore) Logout(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

// UpsertOperator creates or updates an operator (admin only).
func (s *operatorStore) UpsertOperator(username, password, role string) error {
	if username == "" || len(password) < 6 || roleRank[role] == 0 {
		return fmt.Errorf("用户名非空、口令至少 6 位且角色必须为 viewer/cashier/admin")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	salt := authkit.RandomHex(16)
	s.ops[username] = operatorRecord{
		Username: username, Salt: salt,
		Hash: authkit.Hash(salt + ":" + password), Role: role,
	}
	// Revoke existing sessions for this operator so role changes take effect immediately.
	for tok, sess := range s.sessions {
		if sess.Username == username {
			delete(s.sessions, tok)
		}
	}
	return s.saveLocked()
}

func (s *operatorStore) tokenFrom(r *http.Request) string {
	if h := r.Header.Get("Authorization"); len(h) > 7 && h[:7] == "Bearer " {
		return h[7:]
	}
	return r.Header.Get("X-Operator-Token")
}

// WithRole enforces a minimum operator role when auth is enabled.
func (s *operatorStore) WithRole(minRole string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			next(w, r)
			return
		}
		sess, ok := s.Verify(s.tokenFrom(r))
		if !ok {
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先登录收银操作员账号"})
			return
		}
		if roleRank[sess.Role] < roleRank[minRole] {
			httpx.WriteJSON(w, http.StatusForbidden, map[string]any{"error": "操作员权限不足"})
			return
		}
		next(w, r)
	}
}

func (s *operatorStore) Register(mux *http.ServeMux) {
	if s == nil {
		return
	}
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
			return
		}
		token, role, ok := s.Login(req.Username, req.Password)
		if !ok {
			httpx.WriteJSON(w, 401, map[string]any{"error": "账号或口令错误"})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"token": token, "username": req.Username, "role": role})
	})
	mux.HandleFunc("GET /api/auth/me", s.WithRole(roleViewer, func(w http.ResponseWriter, r *http.Request) {
		sess, _ := s.Verify(s.tokenFrom(r))
		httpx.WriteJSON(w, 200, map[string]any{"username": sess.Username, "role": sess.Role})
	}))
	mux.HandleFunc("POST /api/auth/logout", s.WithRole(roleViewer, func(w http.ResponseWriter, r *http.Request) {
		s.Logout(s.tokenFrom(r))
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("POST /api/auth/operators", s.WithRole(roleAdmin, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(&req); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
			return
		}
		if err := s.UpsertOperator(req.Username, req.Password, req.Role); err != nil {
			httpx.WriteJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
	}))
}
