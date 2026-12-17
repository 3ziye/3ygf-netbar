// Package store implements ops device data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS devices (
  id         VARCHAR(64) PRIMARY KEY,
  kind       VARCHAR(32) NOT NULL,
  model      VARCHAR(128) NOT NULL DEFAULT '',
  addr       VARCHAR(128) NOT NULL DEFAULT '',
  status     VARCHAR(16) NOT NULL DEFAULT 'unknown',
  last_check VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS network_events (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  action     VARCHAR(16) NOT NULL,
  created_at VARCHAR(40) NOT NULL
);
`

type Store struct {
	db     *sql.DB
	driver string
}

func Open(sqlitePath, mysqlDSN string) (*Store, error) {
	d, driver, err := db.Open(sqlitePath, mysqlDSN)
	if err != nil {
		return nil, err
	}
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
	}
	s := &Store{db: d, driver: driver}
	// Seed demo devices on first start (skipped if any already exist; in production the inventory is maintained by the admin UI / auto-discovery).
	if n := s.countDevices(); n == 0 {
		_ = s.UpsertDevice("gw-main", "gateway", "iKuai demo", "10.0.0.1", "online")
		_ = s.UpsertDevice("nvr-main", "nvr", "Hikvision demo", "10.0.0.2", "online")
	}
	return s, nil
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) countDevices() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM devices`).Scan(&n)
	return n
}

// UpsertDevice adds or updates a device record.
func (s *Store) UpsertDevice(id, kind, model, addr, status string) error {
	return db.Upsert(s.db, s.driver, "devices", "id", id,
		[]string{"kind", "model", "addr", "status", "last_check"},
		[]any{kind, model, addr, status, time.Now().Format(time.RFC3339)})
}

// Status aggregates gateway and NVR online status.
func (s *Store) Status() (map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, kind, model, addr, status, last_check FROM devices ORDER BY kind, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := []map[string]any{}
	gatewayOnline, nvrOnline := false, false
	for rows.Next() {
		var id, kind, model, addr, status, lastCheck string
		if err := rows.Scan(&id, &kind, &model, &addr, &status, &lastCheck); err != nil {
			return nil, err
		}
		switch kind {
		case "gateway":
			gatewayOnline = gatewayOnline || status == "online"
		case "nvr":
			nvrOnline = nvrOnline || status == "online"
		}
		devices = append(devices, map[string]any{
			"id": id, "kind": kind, "model": model, "addr": addr,
			"status": status, "last_check": lastCheck,
		})
	}
	return map[string]any{
		"gateway_online": gatewayOnline,
		"nvr_online":     nvrOnline,
		"devices":        devices,
		"source":         "opsd",
	}, rows.Err()
}

// RecordNetwork records a check-in allow / check-out deny action (production writes the real result after calling the iKuai / ROS API).
func (s *Store) RecordNetwork(machineID, action string) (map[string]any, error) {
	if action != "allow" && action != "deny" {
		return nil, fmt.Errorf("action 仅支持 allow/deny")
	}
	now := time.Now()
	event := map[string]any{
		"id":         fmt.Sprintf("N-%d-%s", now.UnixMilli(), machineID),
		"machine_id": machineID,
		"action":     action,
		"applied":    true,
		"created_at": now.Format(time.RFC3339),
	}
	if _, err := s.db.Exec(`INSERT INTO network_events (id, machine_id, action, created_at) VALUES(?,?,?,?)`,
		event["id"], machineID, action, event["created_at"]); err != nil {
		return nil, err
	}
	return event, nil
}

// NetworkEvents lists allow/deny events, filterable by machine, up to 100 records.
func (s *Store) NetworkEvents(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, action, created_at FROM network_events`
	args := []any{}
	if machineID != "" {
		query += ` WHERE machine_id=?`
		args = append(args, machineID)
	}
	query += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, createdAt string
		if err := rows.Scan(&id, &mid, &action, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "machine_id": mid, "action": action, "created_at": createdAt})
	}
	return out, rows.Err()
}
