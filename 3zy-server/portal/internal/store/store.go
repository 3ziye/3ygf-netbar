// Package store is portald's data storage: client events and remote commands.
// SQLite (transitional) or MySQL, using one dialect-compatible schema.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS events (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL DEFAULT '',
  type       VARCHAR(32) NOT NULL,
  payload    VARCHAR(2048) NOT NULL DEFAULT '{}',
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_events_created ON events(created_at);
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
CREATE TABLE IF NOT EXISTS alert_dispatches (
  machine_id VARCHAR(64) NOT NULL,
  alert_id   VARCHAR(64) NOT NULL,
  created_at VARCHAR(40) NOT NULL,
  PRIMARY KEY (machine_id, alert_id)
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
	// Upgrade old DB: add the command result column.
	if err := db.EnsureColumns(d, driver, "commands", map[string]string{
		"result": "VARCHAR(255) NOT NULL DEFAULT ''",
	}); err != nil {
		d.Close()
		return nil, err
	}
	return &Store{db: d, driver: driver}, nil
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

// SaveEvent stores a client-reported event; a retried event with the same ID is not inserted twice.
func (s *Store) SaveEvent(id, machineID, eventType, payload string) error {
	now := time.Now().Format(time.RFC3339)
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO events (id, machine_id, type, payload, created_at)
			VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, id, machineID, eventType, payload, now)
		return err
	}
	_, err := s.db.Exec(`INSERT IGNORE INTO events (id, machine_id, type, payload, created_at)
		VALUES(?,?,?,?,?)`, id, machineID, eventType, payload, now)
	return err
}

// Events returns recent events (up to 200).
func (s *Store) Events() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, machine_id, type, payload, created_at FROM events ORDER BY created_at DESC, id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, typ, payload, createdAt string
		if err := rows.Scan(&id, &mid, &typ, &payload, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "type": typ, "payload": rawJSON(payload), "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// CreateCommand creates a remote command.
func (s *Store) CreateCommand(machineID, action, payload string) (map[string]any, error) {
	now := time.Now()
	cmd := map[string]any{
		"id":         fmt.Sprintf("CMD-%d-%s", now.UnixMilli(), machineID),
		"machine_id": machineID,
		"action":     action,
		"payload":    rawJSON(payload),
		"status":     "pending",
		"created_at": now.Format(time.RFC3339),
	}
	_, err := s.db.Exec(`INSERT INTO commands (id, machine_id, action, payload, status, created_at, acked_at)
		VALUES(?,?,?,?,?,?,'')`,
		cmd["id"], machineID, action, payload, cmd["status"], cmd["created_at"])
	if err != nil {
		return nil, err
	}
	return cmd, nil
}

// PendingCommands returns a seat's pending commands; fetching them marks them sent (delivered at least once).
//
// Semantics: the sent state does not mean the seat received the command, only that it was "delivered to the seat".
// If a seat goes offline before acknowledging, the command stays in sent state. So both pending and sent are returned here
// to guarantee "at-least-once delivery"; final termination is handled by ack (acknowledged) and done/failed (execution result).
// The seat deduplicates by command ID, so redelivery does not cause duplicate execution.
func (s *Store) PendingCommands(machineID string) ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, machine_id, action, payload, status, result, created_at
		FROM commands WHERE machine_id=? AND status IN ('pending','sent') ORDER BY created_at LIMIT 20`, machineID)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, payload, st, result, createdAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action,
			"payload": rawJSON(payload), "status": st, "result": result,
			"created_at": createdAt,
		})
	}
	rows.Close()
	for _, c := range out {
		_, _ = s.db.Exec(`UPDATE commands SET status='sent' WHERE id=?`, c["id"])
	}
	return out, nil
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

// CompleteCommand writes back a command's execution result (done / failed).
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

// Commands lists commands (optionally filtered by seat, most recent 100, including results).
func (s *Store) Commands(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, action, payload, status, result, created_at, acked_at FROM commands`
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
		var id, mid, action, payload, st, result, createdAt, ackedAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt, &ackedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action, "payload": rawJSON(payload),
			"status": st, "result": result, "created_at": createdAt, "acked_at": ackedAt,
		})
	}
	return out, rows.Err()
}

// MarkAlertDispatched records a billing alert push. It returns true only for the
// first delivery of (machine, alert), so dedup survives a portald restart.
func (s *Store) MarkAlertDispatched(machineID, alertID string) (bool, error) {
	var res sql.Result
	var err error
	if s.driver == "sqlite" {
		res, err = s.db.Exec(`INSERT INTO alert_dispatches (machine_id, alert_id, created_at)
			VALUES(?,?,?) ON CONFLICT(machine_id, alert_id) DO NOTHING`, machineID, alertID, time.Now().Format(time.RFC3339))
	} else {
		res, err = s.db.Exec(`INSERT IGNORE INTO alert_dispatches (machine_id, alert_id, created_at)
			VALUES(?,?,?)`, machineID, alertID, time.Now().Format(time.RFC3339))
	}
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// CommandStats returns command counts by status/action and the recent failures,
// for categorized monitoring of remote-command results.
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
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

func rawJSON(s string) any {
	var v any = map[string]any{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return map[string]any{}
	}
	return v
}
