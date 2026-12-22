package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// This file implements get/put/list/delete for the generic idc_kv table.
// Login sessions, theme templates, patches, servers, and client machine states all live here as JSON values.
// Keys use the "prefix:ID" form; list filters by prefix.

// kvPut writes a JSON value.
func (s *Store) kvPut(key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if s.db != nil {
		if s.driver == "sqlite" {
			_, err = s.db.Exec(`INSERT INTO idc_kv(k,v,updated_at) VALUES(?,?,datetime('now'))
				ON CONFLICT(k) DO UPDATE SET v=excluded.v, updated_at=datetime('now')`, key, data)
		} else {
			_, err = s.db.Exec(`INSERT INTO idc_kv(k,v,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)
				ON DUPLICATE KEY UPDATE v=VALUES(v), updated_at=CURRENT_TIMESTAMP`, key, data)
		}
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kv[key] = data
	return s.saveKVLocked()
}

// kvGet reads a JSON value; returns nil, false if not found.
func (s *Store) kvGet(key string) ([]byte, bool, error) {
	if s.db != nil {
		var data []byte
		err := s.db.QueryRow(`SELECT v FROM idc_kv WHERE k=?`, key).Scan(&data)
		if err != nil {
			if err == sql.ErrNoRows {
				return nil, false, nil
			}
			return nil, false, err
		}
		return data, true, nil
	}
	s.mu.RLock()
	data, ok := s.kv[key]
	s.mu.RUnlock()
	return data, ok, nil
}

// kvList returns all JSON values whose keys start with prefix, sorted by key.
func (s *Store) kvList(prefix string) ([][]byte, error) {
	if s.db != nil {
		rows, err := s.db.Query(`SELECT v FROM idc_kv WHERE k LIKE ? ORDER BY k`, prefix+"%")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := [][]byte{}
		for rows.Next() {
			var data []byte
			if err := rows.Scan(&data); err == nil {
				out = append(out, data)
			}
		}
		return out, nil
	}
	s.mu.RLock()
	keys := make([]string, 0, len(s.kv))
	for k := range s.kv {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([][]byte, 0, len(keys))
	for _, k := range keys {
		out = append(out, s.kv[k])
	}
	s.mu.RUnlock()
	return out, nil
}

// kvListKeys returns the keys matching a prefix (e.g. for session cleanup).
func (s *Store) kvListKeys(prefix string) ([]string, error) {
	if s.db != nil {
		rows, err := s.db.Query(`SELECT k FROM idc_kv WHERE k LIKE ? ORDER BY k`, prefix+"%")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err == nil {
				out = append(out, k)
			}
		}
		return out, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []string{}
	for k := range s.kv {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

// kvDelete removes a key.
func (s *Store) kvDelete(key string) error {
	if s.db != nil {
		_, err := s.db.Exec(`DELETE FROM idc_kv WHERE k=?`, key)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.kv, key)
	return s.saveKVLocked()
}

// saveKVLocked persists kv.json in file mode; the caller holds the write lock.
func (s *Store) saveKVLocked() error {
	b, err := json.MarshalIndent(s.kv, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.root, "kv.json"), b, 0o644)
}
