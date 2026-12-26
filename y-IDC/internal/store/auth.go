package store

import (
	"encoding/json"
	"time"
)

// This file adds the auth/enrollment/channel entities to the generic idc_kv
// store. Keys are "prefix:ID"; all three storage modes (MySQL/SQLite/file) are
// supported without a schema migration.

// ===== Mobile users and their tokens =====

type IDCUser struct {
	UserID    string `json:"user_id"`
	Phone     string `json:"phone"`
	UnionID   string `json:"unionid,omitempty"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) SaveIDCUser(u IDCUser) error {
	if u.CreatedAt == "" {
		u.CreatedAt = time.Now().Format(time.RFC3339)
	}
	return s.kvPut("idu:"+u.UserID, u)
}

func (s *Store) IDCUser(userID string) (*IDCUser, error) {
	b, ok, err := s.kvGet("idu:" + userID)
	if err != nil || !ok {
		return nil, err
	}
	var u IDCUser
	if err := json.Unmarshal(b, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// IDCUserByPhone finds a user by normalized phone (linear over the small user set).
func (s *Store) IDCUserByPhone(phone string) (*IDCUser, error) {
	list, err := s.kvList("idu:")
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		var u IDCUser
		if json.Unmarshal(b, &u) == nil && u.Phone == phone {
			return &u, nil
		}
	}
	return nil, nil
}

type IDCToken struct {
	Hash      string `json:"hash"`
	UserID    string `json:"user_id"`
	Kind      string `json:"kind"` // u (mobile) | s (store)
	ExpiresAt string `json:"expires_at"`
	RevokedAt string `json:"revoked_at,omitempty"`
}

func (s *Store) SaveIDCToken(t IDCToken) error {
	return s.kvPut("idct:"+t.Hash, t)
}

func (s *Store) IDCToken(hash string) (*IDCToken, error) {
	b, ok, err := s.kvGet("idct:" + hash)
	if err != nil || !ok {
		return nil, err
	}
	var t IDCToken
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) RevokeIDCToken(hash string) error {
	t, err := s.IDCToken(hash)
	if err != nil || t == nil {
		return err
	}
	t.RevokedAt = time.Now().Format(time.RFC3339)
	return s.SaveIDCToken(*t)
}

// ===== Enrollment codes and pending scan requests =====

type EnrollCode struct {
	CodeHash  string `json:"code_hash"`
	ServerID  string `json:"server_id"`
	ExpiresAt string `json:"expires_at"`
	UsedAt    string `json:"used_at,omitempty"`
}

func (s *Store) SaveEnrollCode(c EnrollCode) error { return s.kvPut("enrc:"+c.CodeHash, c) }

func (s *Store) EnrollCode(codeHash string) (*EnrollCode, error) {
	b, ok, err := s.kvGet("enrc:" + codeHash)
	if err != nil || !ok {
		return nil, err
	}
	var c EnrollCode
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

type EnrollRequest struct {
	RID       string `json:"rid"`
	ProofHash string `json:"proof_hash"`
	Status    string `json:"status"` // pending | approved | expired
	ServerID  string `json:"server_id,omitempty"`
	Code      string `json:"code,omitempty"` // plaintext one-time code, shown once on approve
	StoreName string `json:"store_name,omitempty"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

func (s *Store) SaveEnrollRequest(r EnrollRequest) error { return s.kvPut("enrr:"+r.RID, r) }

func (s *Store) EnrollRequest(rid string) (*EnrollRequest, error) {
	b, ok, err := s.kvGet("enrr:" + rid)
	if err != nil || !ok {
		return nil, err
	}
	var r EnrollRequest
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) EnrollRequests() ([]EnrollRequest, error) {
	list, err := s.kvList("enrr:")
	if err != nil {
		return nil, err
	}
	out := []EnrollRequest{}
	for _, b := range list {
		var r EnrollRequest
		if json.Unmarshal(b, &r) == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

// ===== Nonce anti-replay (server login), TTL handled by caller =====

func (s *Store) MarkNonce(nonce string) (bool, error) {
	_, ok, err := s.kvGet("nonce:" + nonce)
	if err != nil {
		return false, err
	}
	if ok {
		return false, nil
	}
	return true, s.kvPut("nonce:"+nonce, time.Now().Format(time.RFC3339))
}

// ===== Enrolled store secret hash (HMAC key = SHA256(raw secret)) =====

// SaveServerSecretHash stores the derived HMAC key for an enrolled store.
func (s *Store) SaveServerSecretHash(serverID, hash string) error {
	return s.kvPut("srvsec:"+serverID, hash)
}

// ServerSecretHash returns the stored HMAC key for a store.
func (s *Store) ServerSecretHash(serverID string) (string, bool, error) {
	b, ok, err := s.kvGet("srvsec:" + serverID)
	if err != nil || !ok {
		return "", ok, err
	}
	var hash string
	if json.Unmarshal(b, &hash) != nil {
		return "", false, nil
	}
	return hash, true, nil
}

// ===== OTP codes (phone -> code hash + expiry) =====

type OTPEntry struct {
	CodeHash  string `json:"code_hash"`
	ExpiresAt string `json:"expires_at"`
	Attempts  int    `json:"attempts"`
}

func (s *Store) SaveOTP(phone string, e OTPEntry) error { return s.kvPut("otp:"+phone, e) }

func (s *Store) OTP(phone string) (*OTPEntry, error) {
	b, ok, err := s.kvGet("otp:" + phone)
	if err != nil || !ok {
		return nil, err
	}
	var e OTPEntry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	return &e, nil
}
