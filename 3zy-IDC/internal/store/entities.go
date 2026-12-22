package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"netbar-idc/protocol"
)

// This file persists login sessions, theme templates, patches, servers, and client machine states.
// Key prefixes: sess: / theme: / patch: / pkg: / upd: / srv: / mach:<serverID>:

// ===== Login sessions =====

type sessionValue struct {
	Username  string `json:"username"`
	Role      string `json:"role"`
	ExpiresAt string `json:"expires_at"`
}

// CreateSession creates an admin login session valid for duration.
func (s *Store) CreateSession(token, username, role string, duration time.Duration) (string, error) {
	exp := time.Now().Add(duration).UTC().Format(time.RFC3339)
	if err := s.kvPut("sess:"+token, sessionValue{Username: username, Role: role, ExpiresAt: exp}); err != nil {
		return "", err
	}
	return exp, nil
}

// SessionValid checks whether a session token exists and has not expired.
func (s *Store) SessionValid(token string) bool {
	if token == "" {
		return false
	}
	data, ok, err := s.kvGet("sess:" + token)
	if err != nil || !ok {
		return false
	}
	var v sessionValue
	if json.Unmarshal(data, &v) != nil {
		return false
	}
	exp, err := time.Parse(time.RFC3339, v.ExpiresAt)
	if err != nil {
		return false
	}
	return time.Now().Before(exp)
}

// DeleteSession logs out by removing the session.
func (s *Store) DeleteSession(token string) error { return s.kvDelete("sess:" + token) }

// ===== Patches =====

// SavePatch inserts or replaces a patch.
func (s *Store) SavePatch(p protocol.PatchRecord) error {
	if p.CreatedAt == "" {
		p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.kvPut("patch:"+p.ID, p)
}

// ListPatches returns all patches (by effective time, then creation time, newest first).
func (s *Store) ListPatches() ([]protocol.PatchRecord, error) {
	items, err := s.kvList("patch:")
	if err != nil {
		return nil, err
	}
	out := make([]protocol.PatchRecord, 0, len(items))
	for _, raw := range items {
		var p protocol.PatchRecord
		if json.Unmarshal(raw, &p) == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].EffectiveAt == out[j].EffectiveAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].EffectiveAt > out[j].EffectiveAt
	})
	return out, nil
}

// DeletePatch removes a patch.
func (s *Store) DeletePatch(id string) error { return s.kvDelete("patch:" + id) }

// PatchConfig builds the client-facing patch list: only enabled patches whose effective time has passed.
func (s *Store) PatchConfig() (*protocol.PatchConfig, error) {
	patches, err := s.ListPatches()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	active := make([]protocol.PatchRecord, 0, len(patches))
	for _, p := range patches {
		if !p.Enabled {
			continue
		}
		if p.EffectiveAt != "" {
			t, err := time.Parse(time.RFC3339, p.EffectiveAt)
			if err == nil && now.Before(t) {
				continue // Scheduled effective time not reached yet
			}
		}
		active = append(active, p)
	}
	return &protocol.PatchConfig{GeneratedAt: now.UTC().Format(time.RFC3339), PollSeconds: 3600, Patches: active}, nil
}

// ===== Special resources: update packages =====

// SavePackage inserts or replaces an update package record.
func (s *Store) SavePackage(p protocol.PackageRecord) error {
	if p.CreatedAt == "" {
		p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.kvPut("pkg:"+p.ID, p)
}

// GetPackage reads one update package record; nil when missing.
func (s *Store) GetPackage(id string) (*protocol.PackageRecord, error) {
	data, ok, err := s.kvGet("pkg:" + id)
	if err != nil || !ok {
		return nil, err
	}
	var p protocol.PackageRecord
	if json.Unmarshal(data, &p) != nil {
		return nil, fmt.Errorf("更新包数据损坏: %s", id)
	}
	return &p, nil
}

// ListPackages returns all update packages (newest first).
func (s *Store) ListPackages() ([]protocol.PackageRecord, error) {
	items, err := s.kvList("pkg:")
	if err != nil {
		return nil, err
	}
	out := make([]protocol.PackageRecord, 0, len(items))
	for _, raw := range items {
		var p protocol.PackageRecord
		if json.Unmarshal(raw, &p) == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// DeletePackage removes an update package record.
func (s *Store) DeletePackage(id string) error { return s.kvDelete("pkg:" + id) }

// ===== Store-server reported installed package versions =====

// SaveServerUpdates stores the latest update-package versions reported by a store server.
func (s *Store) SaveServerUpdates(u protocol.ServerUpdates) error {
	if u.UpdatedAt == "" {
		u.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.kvPut("upd:"+u.ServerID, u)
}

// ListServerUpdates returns the latest reported package versions of all servers.
func (s *Store) ListServerUpdates() ([]protocol.ServerUpdates, error) {
	items, err := s.kvList("upd:")
	if err != nil {
		return nil, err
	}
	out := make([]protocol.ServerUpdates, 0, len(items))
	for _, raw := range items {
		var u protocol.ServerUpdates
		if json.Unmarshal(raw, &u) == nil {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

// ===== Server login tokens =====

// SaveServerToken stores a server session token. Without an explicit expiry it
// is valid for 24h; HMAC login passes the same expiry as the nbi_s_ token so
// both token stores agree on when the session ends.
func (s *Store) SaveServerToken(serverID, token string, exp ...time.Time) error {
	end := time.Now().Add(24 * time.Hour)
	if len(exp) > 0 {
		end = exp[0]
	}
	return s.kvPut("srvtoken:"+serverID, map[string]string{"token": token, "expires_at": end.UTC().Format(time.RFC3339)})
}

// ServerTokenValid checks a token reported by a server.
func (s *Store) ServerTokenValid(serverID, token string) bool {
	if token == "" {
		return false
	}
	data, ok, err := s.kvGet("srvtoken:" + serverID)
	if err != nil || !ok {
		return false
	}
	var v struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}
	if json.Unmarshal(data, &v) != nil || v.Token != token {
		return false
	}
	exp, err := time.Parse(time.RFC3339, v.ExpiresAt)
	return err == nil && time.Now().Before(exp)
}

// ===== Servers =====

// SaveServer registers or updates a store server.
func (s *Store) SaveServer(sv protocol.ServerRecord) error {
	if sv.CreatedAt == "" {
		sv.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.kvPut("srv:"+sv.ServerID, sv)
}

// ListServers returns all store servers (most recently logged in first).
func (s *Store) ListServers() ([]protocol.ServerRecord, error) {
	items, err := s.kvList("srv:")
	if err != nil {
		return nil, err
	}
	out := make([]protocol.ServerRecord, 0, len(items))
	for _, raw := range items {
		var sv protocol.ServerRecord
		if json.Unmarshal(raw, &sv) == nil {
			out = append(out, sv)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastLogin > out[j].LastLogin })
	return out, nil
}

// GetServer reads a single server.
func (s *Store) GetServer(serverID string) (*protocol.ServerRecord, error) {
	data, ok, err := s.kvGet("srv:" + serverID)
	if err != nil || !ok {
		return nil, err
	}
	var sv protocol.ServerRecord
	if json.Unmarshal(data, &sv) != nil {
		return nil, fmt.Errorf("服务端数据损坏: %s", serverID)
	}
	return &sv, nil
}

// ===== Client machine states =====

// ReplaceMachines overwrites a server's machine list from one report: deletes old entries, then writes new ones.
func (s *Store) ReplaceMachines(serverID string, machines []protocol.MachineState) error {
	prefix := "mach:" + serverID + ":"
	keys, err := s.kvListKeys(prefix)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := s.kvDelete(k); err != nil {
			return err
		}
	}
	for _, m := range machines {
		if m.MachineID == "" {
			continue
		}
		if m.LastSeen == "" {
			m.LastSeen = time.Now().UTC().Format(time.RFC3339)
		}
		if err := s.kvPut(prefix+m.MachineID, m); err != nil {
			return err
		}
	}
	return nil
}

// ListMachines returns the machines under a server; all machines when serverID is empty.
func (s *Store) ListMachines(serverID string) ([]protocol.MachineState, error) {
	prefix := "mach:"
	if serverID != "" {
		prefix = "mach:" + serverID + ":"
	}
	items, err := s.kvList(prefix)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.MachineState, 0, len(items))
	for _, raw := range items {
		var m protocol.MachineState
		if json.Unmarshal(raw, &m) == nil {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MachineID < out[j].MachineID })
	return out, nil
}

// ServerDetail assembles server details plus the machine list.
func (s *Store) ServerDetail(serverID string) (*protocol.ServerDetail, error) {
	sv, err := s.GetServer(serverID)
	if err != nil || sv == nil {
		return nil, err
	}
	machines, err := s.ListMachines(serverID)
	if err != nil {
		return nil, err
	}
	d := &protocol.ServerDetail{ServerRecord: *sv, Machines: machines}
	// Fall back to the actual reported count when the server's self-reported machine count is zero.
	if d.MachineN == 0 {
		d.MachineN = len(machines)
	}
	return d, nil
}

// normalizeID canonicalizes IDs (lowercase, trimmed) for uniqueness.
func normalizeID(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ===== Server game resource update progress =====

// SaveGameProgress stores one update-progress record (keyed by serverID + gameID).
func (s *Store) SaveGameProgress(p protocol.GameProgress) error {
	if p.UpdatedAt == "" {
		p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.kvPut("gprog:"+normalizeID(p.ServerID)+":"+normalizeID(p.GameID), p)
}

// ListGameProgress queries update progress; all servers when serverID is empty.
func (s *Store) ListGameProgress(serverID string) ([]protocol.GameProgress, error) {
	prefix := "gprog:"
	if serverID != "" {
		prefix += normalizeID(serverID) + ":"
	}
	items, err := s.kvList(prefix)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.GameProgress, 0, len(items))
	for _, raw := range items {
		var p protocol.GameProgress
		if json.Unmarshal(raw, &p) == nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}
