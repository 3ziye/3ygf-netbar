// Package store keeps the cashier's own operation log only.
// Customer identities and transaction records are never stored on this machine.
package store

import (
	"database/sql"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS operation_logs (
  id         VARCHAR(64) PRIMARY KEY,
  operator   VARCHAR(64) NOT NULL DEFAULT '',
  action     VARCHAR(64) NOT NULL,
  target     VARCHAR(128) NOT NULL DEFAULT '',
  result     VARCHAR(16) NOT NULL,
  detail     VARCHAR(255) NOT NULL DEFAULT '',
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ops_created ON operation_logs(created_at);
CREATE TABLE IF NOT EXISTS call_acks (
  event_id   VARCHAR(64) PRIMARY KEY,
  status     VARCHAR(16) NOT NULL DEFAULT 'handled',
  operator   VARCHAR(64) NOT NULL DEFAULT '',
  updated_at VARCHAR(40) NOT NULL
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
	return &Store{db: d, driver: driver}, nil
}

func (s *Store) Mode() string { return s.driver }
func (s *Store) Close() error { return s.db.Close() }

// Log records a cashier action (no ID numbers, no payment details).
func (s *Store) Log(operator, action, target, result, detail string) error {
	now := time.Now()
	_, err := s.db.Exec(`INSERT INTO operation_logs
		(id, operator, action, target, result, detail, created_at) VALUES(?,?,?,?,?,?,?)`,
		fmt.Sprintf("OP-%d", now.UnixNano()), operator, action, target, result, detail, now.Format(time.RFC3339))
	return err
}

// Operations lists the most recent cashier operations (up to 100).
func (s *Store) Operations() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, operator, action, target, result, detail, created_at
		FROM operation_logs ORDER BY created_at DESC, id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, op, action, target, result, detail, created string
		if err := rows.Scan(&id, &op, &action, &target, &result, &detail, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "operator": op, "action": action, "target": target,
			"result": result, "detail": detail, "created_at": created,
		})
	}
	return out, rows.Err()
}

// AckCall records that a customer call-staff event was handled (status: handled/cancelled).
func (s *Store) AckCall(eventID, status, operator string) error {
	if status == "" {
		status = "handled"
	}
	now := time.Now().Format(time.RFC3339)
	if s.driver == "mysql" {
		_, err := s.db.Exec(`INSERT INTO call_acks (event_id, status, operator, updated_at) VALUES(?,?,?,?)
			ON DUPLICATE KEY UPDATE status=VALUES(status), operator=VALUES(operator), updated_at=VALUES(updated_at)`,
			eventID, status, operator, now)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO call_acks (event_id, status, operator, updated_at) VALUES(?,?,?,?)
		ON CONFLICT(event_id) DO UPDATE SET status=excluded.status, operator=excluded.operator, updated_at=excluded.updated_at`,
		eventID, status, operator, now)
	return err
}

// CallAcks maps event_id -> ack row for enriching the live call list.
func (s *Store) CallAcks() (map[string]map[string]any, error) {
	rows, err := s.db.Query(`SELECT event_id, status, operator, updated_at FROM call_acks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]any{}
	for rows.Next() {
		var id, status, operator, updatedAt string
		if err := rows.Scan(&id, &status, &operator, &updatedAt); err != nil {
			return nil, err
		}
		out[id] = map[string]any{"status": status, "operator": operator, "updated_at": updatedAt}
	}
	return out, rows.Err()
}
