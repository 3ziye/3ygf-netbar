// Package store implements clientmgr data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS machines (
  id             VARCHAR(64) PRIMARY KEY,
  ip             VARCHAR(64) NOT NULL DEFAULT '',
  version        VARCHAR(32) NOT NULL DEFAULT '',
  last_heartbeat VARCHAR(40) NOT NULL DEFAULT '',
  note           VARCHAR(255) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS commands (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  action     VARCHAR(32) NOT NULL,
  payload    VARCHAR(1024) NOT NULL DEFAULT '{}',
  status     VARCHAR(16) NOT NULL DEFAULT 'pending',
  result     VARCHAR(255) NOT NULL DEFAULT '',
  created_at VARCHAR(40) NOT NULL,
  acked_at   VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_commands_machine ON commands(machine_id, status);
`

const heartbeatTimeout = 60 * time.Second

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
	// Upgrade older databases: add the command result column and the machine client-version column.
	if err := db.EnsureColumns(d, driver, "commands", map[string]string{
		"result": "VARCHAR(255) NOT NULL DEFAULT ''",
	}); err != nil {
		d.Close()
		return nil, err
	}
	if err := db.EnsureColumns(d, driver, "machines", map[string]string{
		"version": "VARCHAR(32) NOT NULL DEFAULT ''",
	}); err != nil {
		d.Close()
		return nil, err
	}
	// 客户机以机器名作为唯一 id，由心跳自动注册；清理历史演示机位号。
	_ = s.removeDemoMachines()
	return s, nil
}

func (s *Store) removeDemoMachines() error {
	_, err := s.db.Exec(`DELETE FROM machines WHERE id IN ('A01','A02')`)
	return err
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) countMachines() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM machines`).Scan(&n)
	return n
}

func (s *Store) upsertMachine(id, ip, version, hb string) error {
	return db.Upsert(s.db, s.driver, "machines", "id", id,
		[]string{"ip", "version", "last_heartbeat"}, []any{ip, version, hb})
}

// Heartbeat records a heartbeat and auto-registers unknown machines; ip/version only overwrite stored values when non-empty.
func (s *Store) Heartbeat(machineID, ip, version string) error {
	now := time.Now().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE machines SET last_heartbeat=?,
		ip=CASE WHEN ?<>'' THEN ? ELSE ip END,
		version=CASE WHEN ?<>'' THEN ? ELSE version END WHERE id=?`,
		now, ip, ip, version, version, machineID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return s.upsertMachine(machineID, ip, version, now)
	}
	return nil
}

// Machines lists machines; a heartbeat within 60 seconds counts as online.
func (s *Store) Machines() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, ip, version, last_heartbeat FROM machines ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	now := time.Now()
	for rows.Next() {
		var id, ip, version, hb string
		if err := rows.Scan(&id, &ip, &version, &hb); err != nil {
			return nil, err
		}
		status := "offline"
		if t, err := time.Parse(time.RFC3339, hb); err == nil && now.Sub(t) < heartbeatTimeout {
			status = "online"
		}
		out = append(out, map[string]any{"id": id, "ip": ip, "version": version, "status": status, "last_heartbeat": hb})
	}
	return out, rows.Err()
}

// CreateCommand creates a remote command (lock / unlock / restart / broadcast, etc.).
// A non-empty id is used as-is (kept in sync with portal so result write-back can locate it by the same id).
func (s *Store) CreateCommand(id, machineID, action, payload string) (map[string]any, error) {
	if action == "" {
		return nil, errors.New("action 必填")
	}
	now := time.Now()
	if id == "" {
		id = fmt.Sprintf("CMD-%d-%s", now.UnixMilli(), machineID)
	}
	cmd := map[string]any{
		"id":         id,
		"machine_id": machineID,
		"action":     action,
		"payload":    payload,
		"status":     "pending",
		"created_at": now.Format(time.RFC3339),
	}
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO commands (id, machine_id, action, payload, status, result, created_at, acked_at)
			VALUES(?,?,?,?,?,'',?,'')
			ON CONFLICT(id) DO UPDATE SET action=excluded.action, payload=excluded.payload`,
			cmd["id"], machineID, action, payload, cmd["status"], cmd["created_at"])
		if err != nil {
			return nil, err
		}
		return cmd, nil
	}
	_, err := s.db.Exec(`INSERT INTO commands (id, machine_id, action, payload, status, result, created_at, acked_at)
		VALUES(?,?,?,?,?,'',?,'')
		ON DUPLICATE KEY UPDATE action=VALUES(action), payload=VALUES(payload)`,
		cmd["id"], machineID, action, payload, cmd["status"], cmd["created_at"])
	if err != nil {
		return nil, err
	}
	return cmd, nil
}

// PendingCommands lists commands pending delivery for a machine (up to 20).
//
// Note on semantics: sent only means "delivered to the machine", not that the machine has received it.
// If the machine goes offline before acknowledging, the command stays in sent, so both pending and sent
// are returned here to guarantee "at least once" delivery; terminal states are ack / done / failed,
// and the client deduplicates by ID.
func (s *Store) PendingCommands(machineID string) ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, machine_id, action, payload, status, result, created_at
		FROM commands WHERE machine_id=? AND status IN ('pending','sent') ORDER BY created_at LIMIT 20`, machineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, payload, st, result, createdAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action,
			"payload": jsonRaw(payload), "status": st, "result": result,
			"created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// AckCommand marks a command as acknowledged.
func (s *Store) AckCommand(id string) error {
	res, err := s.db.Exec(`UPDATE commands SET status='acked', acked_at=? WHERE id=?`,
		time.Now().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("指令 %s 不存在", id)
	}
	return nil
}

// CompleteCommand writes back the execution result: sets status to done / failed and records the result text.
func (s *Store) CompleteCommand(id, result string, success bool) error {
	status := "done"
	if !success {
		status = "failed"
	}
	if result == "" {
		result = "已执行"
	}
	res, err := s.db.Exec(`UPDATE commands SET status=?, result=?, acked_at=? WHERE id=?`,
		status, result, time.Now().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("指令 %s 不存在", id)
	}
	return nil
}

// Commands lists commands, filterable by machine and status, up to 100 records.
func (s *Store) Commands(machineID, status string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, action, payload, status, result, created_at, acked_at FROM commands`
	var args []any
	if machineID != "" {
		query += ` WHERE machine_id=?`
		args = append(args, machineID)
	} else if status != "" {
		query += ` WHERE status=?`
		args = append(args, status)
	}
	query += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, payload, st, result, createdAt, ackedAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt, &ackedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action, "payload": jsonRaw(payload),
			"status": st, "result": result, "created_at": createdAt, "acked_at": ackedAt,
		})
	}
	return out, rows.Err()
}

// CommandStats categorizes command outcomes for monitoring (counts by status and
// action, plus the latest failures).
func (s *Store) CommandStats() (map[string]any, error) {
	stats := map[string]any{
		"by_status": map[string]int{}, "by_action": map[string]int{},
		"failed": 0, "total": 0, "recent_failures": []map[string]any{},
	}
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM commands GROUP BY status`)
	if err != nil {
		return nil, err
	}
	byStatus := map[string]int{}
	total := 0
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			rows.Close()
			return nil, err
		}
		byStatus[status] = n
		total += n
	}
	rows.Close()
	rows, err = s.db.Query(`SELECT action, COUNT(*) FROM commands GROUP BY action`)
	if err != nil {
		return nil, err
	}
	byAction := map[string]int{}
	for rows.Next() {
		var action string
		var n int
		if err := rows.Scan(&action, &n); err != nil {
			rows.Close()
			return nil, err
		}
		byAction[action] = n
	}
	rows.Close()
	rows, err = s.db.Query(`SELECT id, machine_id, action, result, created_at FROM commands
		WHERE status='failed' ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	failures := []map[string]any{}
	for rows.Next() {
		var id, mid, action, result, created string
		if err := rows.Scan(&id, &mid, &action, &result, &created); err != nil {
			return nil, err
		}
		failures = append(failures, map[string]any{
			"id": id, "machine_id": mid, "action": action,
			"result": result, "created_at": created,
		})
	}
	stats["by_status"] = byStatus
	stats["by_action"] = byAction
	stats["total"] = total
	stats["failed"] = byStatus["failed"]
	stats["recent_failures"] = failures
	return stats, rows.Err()
}

func jsonRaw(s string) any {
	var v any = map[string]any{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return map[string]any{}
	}
	return v
}
