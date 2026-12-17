// Package store implements audit data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS audit_logs (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  account    VARCHAR(128) NOT NULL DEFAULT '',
  real_name  VARCHAR(128) NOT NULL DEFAULT '',
  id_masked  VARCHAR(64) NOT NULL DEFAULT '',
  verified   INTEGER     NOT NULL DEFAULT 0,
  source     VARCHAR(32) NOT NULL DEFAULT 'cashier',
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_machine ON audit_logs(machine_id);
CREATE TABLE IF NOT EXISTS report_queue (
  id         VARCHAR(64) PRIMARY KEY,
  log_id     VARCHAR(64) NOT NULL,
  target     VARCHAR(64) NOT NULL DEFAULT 'local-audit',
  status     VARCHAR(16) NOT NULL DEFAULT 'pending',
  created_at VARCHAR(40) NOT NULL
);
CREATE TABLE IF NOT EXISTS session_logs (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  account    VARCHAR(128) NOT NULL DEFAULT '',
  action     VARCHAR(16) NOT NULL,
  charged    REAL        NOT NULL DEFAULT 0,
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_session_machine ON session_logs(machine_id);
CREATE INDEX IF NOT EXISTS idx_report_status ON report_queue(status, created_at);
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

// SaveIdentity saves an identity verification record (ID number masked before storage) and queues it for reporting.
func (s *Store) SaveIdentity(machineID, account, realName, idNumber string, verified bool) (map[string]any, error) {
	masked := maskID(idNumber)
	now := time.Now()
	logID := fmt.Sprintf("A-%d-%s", now.UnixMilli(), machineID)
	entry := map[string]any{
		"id": logID, "machine_id": machineID, "account": account,
		"real_name": realName, "id_masked": masked,
		"verified": boolToInt(verified), "source": "cashier",
		"created_at": now.Format(time.RFC3339),
	}
	if _, err := s.db.Exec(`INSERT INTO audit_logs (id, machine_id, account, real_name, id_masked, verified, source, created_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		logID, machineID, account, realName, masked, boolToInt(verified), "cashier", entry["created_at"]); err != nil {
		return nil, err
	}
	// Local audit skeleton: the reporting target is not yet wired to the designated local system, so enqueue in report_queue for now.
	if _, err := s.db.Exec(`INSERT INTO report_queue (id, log_id, target, status, created_at)
		VALUES(?,?,?,?,?)`,
		fmt.Sprintf("R-%d", now.UnixMilli()), logID, "local-audit", "pending", entry["created_at"]); err != nil {
		return nil, err
	}
	return entry, nil
}

// Logs lists audit logs, filterable by machine, up to 100 records.
func (s *Store) Logs(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, account, real_name, id_masked, verified, source, created_at FROM audit_logs`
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
		var id, mid, account, realName, masked, source, createdAt string
		var verified int
		if err := rows.Scan(&id, &mid, &account, &realName, &masked, &verified, &source, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "account": account, "real_name": realName,
			"id_masked": masked, "verified": verified == 1, "source": source, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// SaveSessionLog archives a check-in/check-out usage record reported by portald.
func (s *Store) SaveSessionLog(machineID, account, action string, charged float64) (map[string]any, error) {
	if action != "checkin" && action != "checkout" {
		return nil, fmt.Errorf("action 仅支持 checkin/checkout")
	}
	now := time.Now()
	entry := map[string]any{
		"id": fmt.Sprintf("S-%d-%s", now.UnixMilli(), machineID), "machine_id": machineID,
		"account": account, "action": action, "charged": charged,
		"created_at": now.Format(time.RFC3339),
	}
	if _, err := s.db.Exec(`INSERT INTO session_logs (id, machine_id, account, action, charged, created_at)
		VALUES(?,?,?,?,?,?)`,
		entry["id"], machineID, account, action, charged, entry["created_at"]); err != nil {
		return nil, err
	}
	return entry, nil
}

// SessionLogs lists usage records, filterable by machine, up to 100 records.
func (s *Store) SessionLogs(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, account, action, charged, created_at FROM session_logs`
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
		var id, mid, account, action, createdAt string
		var charged float64
		if err := rows.Scan(&id, &mid, &account, &action, &charged, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "account": account, "action": action,
			"charged": charged, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// PendingReports lists entries awaiting report to the regulator, up to 100 records.
func (s *Store) PendingReports() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, log_id, target, status, created_at FROM report_queue WHERE status='pending' ORDER BY created_at LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, logID, target, status, createdAt string
		if err := rows.Scan(&id, &logID, &target, &status, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "log_id": logID, "target": target,
			"status": status, "created_at": createdAt})
	}
	return out, rows.Err()
}

// ReportEntry is a report queue item (including the audit log content) for the worker to consume.
type ReportEntry struct {
	QueueID  string
	LogID    string
	Target   string
	Machine  string
	Account  string
	RealName string
	IDMasked string
	Verified bool
	Created  string
}

// NextReport fetches one pending report entry (including its log content).
func (s *Store) NextReport() (*ReportEntry, error) {
	row := s.db.QueryRow(`SELECT q.id, q.log_id, q.target, q.created_at,
		l.machine_id, l.account, l.real_name, l.id_masked, l.verified
		FROM report_queue q JOIN audit_logs l ON l.id = q.log_id
		WHERE q.status='pending' ORDER BY q.created_at LIMIT 1`)
	var e ReportEntry
	var verified int
	err := row.Scan(&e.QueueID, &e.LogID, &e.Target, &e.Created,
		&e.Machine, &e.Account, &e.RealName, &e.IDMasked, &verified)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Verified = verified == 1
	return &e, nil
}

// MarkReported marks a report as successfully submitted.
func (s *Store) MarkReported(queueID string) error {
	_, err := s.db.Exec(`UPDATE report_queue SET status='reported' WHERE id=?`, queueID)
	return err
}

// MarkReportFailed marks a report as failed (kept pending for retry; marked failed once the limit is reached).
func (s *Store) MarkReportFailed(queueID string, maxAttempts int) error {
	var attempts int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM report_queue WHERE id=? AND status IN ('pending','failed')`, queueID).Scan(&attempts)
	if err != nil {
		return err
	}
	status := "failed"
	if attempts < maxAttempts {
		status = "pending"
	}
	_, err = s.db.Exec(`UPDATE report_queue SET status=? WHERE id=?`, status, queueID)
	return err
}

// ReportStats returns report queue counts by status.
func (s *Store) ReportStats() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM report_queue GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// maskID masks an ID number, keeping the first 4 and last 2 characters.
func maskID(id string) string {
	runes := []rune(id)
	if len(runes) <= 6 {
		return "***"
	}
	return string(runes[:4]) + "**********" + string(runes[len(runes)-2:])
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
