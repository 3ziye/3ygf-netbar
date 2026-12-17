package store

import (
	"encoding/json"
	"strings"
	"time"

	"netbar-idc/protocol"
)

// CodeAudit is one change to a resource code (creation, bulk import or edit).
// Audit records live in the same KV store in all modes (MySQL/SQLite/file).
type CodeAudit struct {
	Code       string `json:"code"`
	Action     string `json:"action"`
	ResourceID string `json:"resource_id"`
	Name       string `json:"name"`
	Operator   string `json:"operator"`
	At         string `json:"at"`
}

const codeAuditKey = "audit:codes"
const maxCodeAudits = 500

// ResourcesByCode returns every version currently carrying the code (case-insensitive).
func (s *Store) ResourcesByCode(code string) []protocol.Resource {
	code = strings.ToUpper(strings.TrimSpace(code))
	out := []protocol.Resource{}
	if code == "" {
		return out
	}
	for _, r := range s.List().Resources {
		if strings.EqualFold(r.Code, code) {
			out = append(out, r)
		}
	}
	return out
}

// RecordCodeAudit appends one audit entry (oldest first, capped at 500).
func (s *Store) RecordCodeAudit(entry CodeAudit) error {
	if entry.At == "" {
		entry.At = time.Now().Format(time.RFC3339)
	}
	var list []CodeAudit
	if data, ok, err := s.kvGet(codeAuditKey); err == nil && ok {
		_ = json.Unmarshal(data, &list)
	}
	list = append(list, entry)
	if len(list) > maxCodeAudits {
		list = list[len(list)-maxCodeAudits:]
	}
	return s.kvPut(codeAuditKey, list)
}

// CodeAudits lists code changes, optionally filtered by code, newest first.
func (s *Store) CodeAudits(code string) ([]CodeAudit, error) {
	var list []CodeAudit
	data, ok, err := s.kvGet(codeAuditKey)
	if err != nil || !ok {
		return []CodeAudit{}, err
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	out := make([]CodeAudit, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		if code == "" || strings.EqualFold(list[i].Code, code) {
			out = append(out, list[i])
		}
	}
	return out, nil
}
