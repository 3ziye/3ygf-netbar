// Package store implements billing data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS billing_rules (
  id           VARCHAR(64) PRIMARY KEY,
  name         VARCHAR(128) NOT NULL,
  hourly_price DOUBLE      NOT NULL,
  active       INTEGER     NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS sessions (
  id              VARCHAR(64) PRIMARY KEY,
  machine_id      VARCHAR(64) NOT NULL,
  account         VARCHAR(128) NOT NULL,
  status          VARCHAR(16) NOT NULL,
  start_at        VARCHAR(40) NOT NULL,
  end_at          VARCHAR(40) NOT NULL DEFAULT '',
  hourly_price    DOUBLE      NOT NULL,
  initial_balance DOUBLE      NOT NULL,
  charged         DOUBLE      NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sessions_machine ON sessions(machine_id, status);
CREATE TABLE IF NOT EXISTS transactions (
  id         VARCHAR(64) PRIMARY KEY,
  session_id VARCHAR(64) NOT NULL,
  machine_id VARCHAR(64) NOT NULL,
  kind       VARCHAR(32) NOT NULL,
  amount     DOUBLE      NOT NULL,
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_transactions_machine ON transactions(machine_id, created_at);
CREATE TABLE IF NOT EXISTS billing_details (
  id            VARCHAR(64) PRIMARY KEY,
  session_id    VARCHAR(64) NOT NULL,
  machine_id    VARCHAR(64) NOT NULL,
  account       VARCHAR(128) NOT NULL DEFAULT '',
  minute_index  INTEGER NOT NULL,
  amount        DOUBLE NOT NULL,
  balance_after DOUBLE NOT NULL,
  created_at    VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_details_session ON billing_details(session_id, minute_index);
CREATE TABLE IF NOT EXISTS alerts (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  session_id VARCHAR(64) NOT NULL DEFAULT '',
  kind       VARCHAR(32) NOT NULL,
  message    VARCHAR(255) NOT NULL,
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alerts_machine ON alerts(machine_id, created_at);
`

const defaultRuleID = "rule-standard"

// Session is one check-in session, with balance and remaining seconds computed in real time.
type Session struct {
	ID              string  `json:"session_id"`
	MachineID       string  `json:"machine_id"`
	Account         string  `json:"account"`
	Status          string  `json:"status"`
	StartAt         string  `json:"start_at"`
	EndAt           string  `json:"end_at,omitempty"`
	HourlyPrice     float64 `json:"hourly_price"`
	InitialBalance  float64 `json:"initial_balance"`
	Charged         float64 `json:"charged"`
	RemainingSeconds int   `json:"remaining_seconds"`
}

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
	// Default rate rule: 5 CNY/hour (inserted on first start, skipped if it already exists).
	if err := s.UpsertRule(defaultRuleID, "标准时段", 5.0); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) UpsertRule(id, name string, hourly float64) error {
	return db.Upsert(s.db, s.driver, "billing_rules", "id", id,
		[]string{"name", "hourly_price", "active"}, []any{name, hourly, 1})
}

func (s *Store) defaultPrice() float64 {
	var price float64
	err := s.db.QueryRow(`SELECT hourly_price FROM billing_rules WHERE active=1 ORDER BY id LIMIT 1`).Scan(&price)
	if err != nil || price <= 0 {
		return 5.0
	}
	return price
}

func nowStr() string { return time.Now().Format(time.RFC3339) }

// Checkin starts a session; rejects the request if the machine already has an active session.
func (s *Store) Checkin(machineID, account string, balance float64) (*Session, error) {
	var existing string
	err := s.db.QueryRow(`SELECT id FROM sessions WHERE machine_id=? AND status='active'`, machineID).Scan(&existing)
	if err == nil {
		return nil, fmt.Errorf("机位 %s 已在上机（会话 %s）", machineID, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	price := s.defaultPrice()
	sess := &Session{
		ID:             fmt.Sprintf("BS-%s-%d", machineID, time.Now().UnixMilli()),
		MachineID:      machineID,
		Account:        account,
		Status:         "active",
		StartAt:        nowStr(),
		HourlyPrice:    price,
		InitialBalance: balance,
	}
	_, err = s.db.Exec(`INSERT INTO sessions
		(id, machine_id, account, status, start_at, end_at, hourly_price, initial_balance, charged)
		VALUES(?,?,?,?,?,'',?,?,0)`,
		sess.ID, sess.MachineID, sess.Account, sess.Status, sess.StartAt, sess.HourlyPrice, sess.InitialBalance)
	if err != nil {
		return nil, err
	}
	s.live(sess, time.Now())
	return sess, nil
}

// ActiveSession returns the machine's current active session (balance and remaining seconds computed in real time).
func (s *Store) ActiveSession(machineID string) (*Session, error) {
	sess, err := s.loadActive(machineID)
	if err != nil {
		return nil, err
	}
	s.live(sess, time.Now())
	return sess, nil
}

func (s *Store) loadActive(machineID string) (*Session, error) {
	row := s.db.QueryRow(`SELECT id, machine_id, account, status, start_at, hourly_price, initial_balance
		FROM sessions WHERE machine_id=? AND status='active'`, machineID)
	var sess Session
	err := row.Scan(&sess.ID, &sess.MachineID, &sess.Account, &sess.Status, &sess.StartAt, &sess.HourlyPrice, &sess.InitialBalance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// live computes the amount charged and the remainder from the start time up to now.
func (s *Store) live(sess *Session, now time.Time) {
	start, err := time.Parse(time.RFC3339, sess.StartAt)
	if err != nil {
		start = now
	}
	hours := now.Sub(start).Hours()
	if hours < 0 {
		hours = 0
	}
	sess.Charged = round2(hours * sess.HourlyPrice)
	left := sess.InitialBalance - sess.Charged
	if left < 0 {
		left = 0
	}
	sess.RemainingSeconds = int(left / sess.HourlyPrice * 3600)
}

// ActiveSessions returns all active sessions (for probing / aggregation), each computed in real time.
func (s *Store) ActiveSessions() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, machine_id, account, status, start_at, hourly_price, initial_balance
		FROM sessions WHERE status='active' ORDER BY start_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	now := time.Now()
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.ID, &sess.MachineID, &sess.Account, &sess.Status, &sess.StartAt, &sess.HourlyPrice, &sess.InitialBalance); err != nil {
			return nil, err
		}
		s.live(&sess, now)
		out = append(out, map[string]any{
			"session_id": sess.ID, "machine_id": sess.MachineID, "account": sess.Account,
			"status": sess.Status, "start_at": sess.StartAt, "hourly_price": sess.HourlyPrice,
			"initial_balance": sess.InitialBalance, "charged": sess.Charged,
			"remaining_seconds": sess.RemainingSeconds,
		})
	}
	return out, rows.Err()
}

// Checkout ends a session and writes the transaction record.
func (s *Store) Checkout(sessionID string) (*Session, error) {
	row := s.db.QueryRow(`SELECT id, machine_id, account, status, start_at, hourly_price, initial_balance
		FROM sessions WHERE id=?`, sessionID)
	var sess Session
	err := row.Scan(&sess.ID, &sess.MachineID, &sess.Account, &sess.Status, &sess.StartAt, &sess.HourlyPrice, &sess.InitialBalance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("会话 %s 不存在", sessionID)
	}
	if err != nil {
		return nil, err
	}
	if sess.Status != "active" {
		return nil, fmt.Errorf("会话 %s 状态为 %s，不能重复结算", sessionID, sess.Status)
	}
	end := time.Now()
	s.live(&sess, end)
	sess.Status = "ended"
	sess.EndAt = end.Format(time.RFC3339)
	if _, err := s.db.Exec(`UPDATE sessions SET status=?, end_at=?, charged=? WHERE id=?`,
		sess.Status, sess.EndAt, sess.Charged, sess.ID); err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
		VALUES(?,?,?,?,?,?)`,
		fmt.Sprintf("T-%d-%s", end.UnixMilli(), sess.MachineID), sess.ID, sess.MachineID,
		"checkout", sess.Charged, nowStr()); err != nil {
		return nil, err
	}
	return &sess, nil
}

// ListTransactions returns recent transactions, optionally for one machine, up to 100 records.
func (s *Store) ListTransactions(machineID string) ([]map[string]any, error) {
	query := `SELECT id, session_id, machine_id, kind, amount, created_at FROM transactions`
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
		var id, sessionID, mid, kind, createdAt string
		var amount float64
		if err := rows.Scan(&id, &sessionID, &mid, &kind, &amount, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "session_id": sessionID, "machine_id": mid,
			"kind": kind, "amount": amount, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// ---------------------------------------------------------------- Billing details and alerts

// Alert thresholds.
const (
	WarnBalance = 5.0  // alert when balance falls below this value
	WarnSeconds = 300  // alert when remaining seconds fall below this value (5 minutes)
)

// Tick is the billing tick: writes one detail row per minute for every active session,
// and raises alerts when balance or remaining time runs low. Returns the number of detail and alert rows written.
func (s *Store) Tick() (int, int, error) {
	rows, err := s.db.Query(`SELECT id, machine_id, account, status, start_at, hourly_price, initial_balance
		FROM sessions WHERE status='active' ORDER BY start_at`)
	if err != nil {
		return 0, 0, err
	}
	type liveSession struct {
		sess   Session
		minute int
	}
	var sessions []liveSession
	now := time.Now()
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.ID, &sess.MachineID, &sess.Account, &sess.Status,
			&sess.StartAt, &sess.HourlyPrice, &sess.InitialBalance); err != nil {
			rows.Close()
			return 0, 0, err
		}
		s.live(&sess, now)
		start, err := time.Parse(time.RFC3339, sess.StartAt)
		if err != nil {
			start = now
		}
		sessions = append(sessions, liveSession{sess: sess, minute: int(now.Sub(start).Minutes())})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	details, alerts := 0, 0
	for _, ls := range sessions {
		// Highest minute already persisted, to avoid duplicate writes.
		var lastMinute int
		_ = s.db.QueryRow(`SELECT COALESCE(MAX(minute_index), -1) FROM billing_details WHERE session_id=?`,
			ls.sess.ID).Scan(&lastMinute)
		if ls.minute > lastMinute {
			for m := lastMinute + 1; m <= ls.minute; m++ {
				amount := round2(ls.sess.HourlyPrice / 60)
				balanceAfter := round2(ls.sess.InitialBalance - ls.sess.Charged)
				if _, err := s.db.Exec(`INSERT INTO billing_details
					(id, session_id, machine_id, account, minute_index, amount, balance_after, created_at)
					VALUES(?,?,?,?,?,?,?,?)`,
					fmt.Sprintf("D-%s-%04d", ls.sess.ID, m), ls.sess.ID, ls.sess.MachineID,
					ls.sess.Account, m, amount, balanceAfter, nowStr()); err != nil {
					return details, alerts, err
				}
				details++
			}
		}
		// Low-balance alert (raised at most once per session).
		balance := round2(ls.sess.InitialBalance - ls.sess.Charged)
		if balance <= WarnBalance {
			if n, err := s.raiseAlert(ls.sess, "balance_low",
				fmt.Sprintf("余额仅剩 %.2f 元，请及时充值", balance)); err != nil {
				return details, alerts, err
			} else {
				alerts += n
			}
		}
		// Low-time alert.
		if ls.sess.RemainingSeconds > 0 && ls.sess.RemainingSeconds <= WarnSeconds {
			if n, err := s.raiseAlert(ls.sess, "time_low",
				fmt.Sprintf("剩余时间不足 %d 分钟，请及时续费", WarnSeconds/60)); err != nil {
				return details, alerts, err
			} else {
				alerts += n
			}
		}
	}
	return details, alerts, nil
}

// raiseAlert creates an alert; only one alert per session and kind is ever created (idempotent).
func (s *Store) raiseAlert(sess Session, kind, message string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM alerts WHERE session_id=? AND kind=?`, sess.ID, kind).Scan(&n)
	if err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	now := time.Now()
	if _, err := s.db.Exec(`INSERT INTO alerts (id, machine_id, session_id, kind, message, created_at)
		VALUES(?,?,?,?,?,?)`,
		fmt.Sprintf("AL-%d-%s", now.UnixMilli(), sess.MachineID), sess.MachineID, sess.ID,
		kind, message, now.Format(time.RFC3339)); err != nil {
		return 0, err
	}
	return 1, nil
}

// Details lists billing details, filterable by session or machine.
func (s *Store) Details(sessionID, machineID string) ([]map[string]any, error) {
	query := `SELECT id, session_id, machine_id, account, minute_index, amount, balance_after, created_at
		FROM billing_details`
	var args []any
	if sessionID != "" {
		query += ` WHERE session_id=?`
		args = append(args, sessionID)
	} else if machineID != "" {
		query += ` WHERE machine_id=?`
		args = append(args, machineID)
	}
	query += ` ORDER BY created_at DESC, minute_index DESC LIMIT 200`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, sessionID, mid, account, createdAt string
		var minute int
		var amount, balanceAfter float64
		if err := rows.Scan(&id, &sessionID, &mid, &account, &minute, &amount, &balanceAfter, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "session_id": sessionID, "machine_id": mid, "account": account,
			"minute_index": minute, "amount": amount, "balance_after": balanceAfter,
			"created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// Alerts lists alerts, filterable by machine, up to 100 records.
func (s *Store) Alerts(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, session_id, kind, message, created_at FROM alerts`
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
		var id, mid, sessionID, kind, message, createdAt string
		if err := rows.Scan(&id, &mid, &sessionID, &kind, &message, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "session_id": sessionID,
			"kind": kind, "message": message, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// DailyStats aggregates billing data for one day (date is YYYY-MM-DD, matched by RFC3339 prefix).
// Returns sessions (check-in count), revenue (turnover), and seat_hours (time used; active sessions are computed up to now).
func (s *Store) DailyStats(date string) (map[string]any, error) {
	out := map[string]any{"date": date, "sessions": 0, "revenue": 0.0, "seat_hours": 0.0}
	var sessions int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE start_at LIKE ?`, date+"%").Scan(&sessions); err != nil {
		return nil, err
	}
	var revenue float64
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM transactions WHERE created_at LIKE ?`, date+"%").Scan(&revenue); err != nil {
		return nil, err
	}
	var seatHours float64
	rows, err := s.db.Query(`SELECT start_at, end_at FROM sessions WHERE start_at LIKE ? OR (end_at != '' AND end_at LIKE ?)`, date+"%", date+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	for rows.Next() {
		var startAt, endAt string
		if err := rows.Scan(&startAt, &endAt); err != nil {
			continue
		}
		start, err1 := time.Parse(time.RFC3339, startAt)
		var end time.Time
		var err2 error
		if endAt != "" {
			end, err2 = time.Parse(time.RFC3339, endAt)
		} else {
			end, err2 = now, nil
		}
		if err1 != nil || err2 != nil || end.Before(start) {
			continue
		}
		seatHours += end.Sub(start).Hours()
	}
	out["sessions"] = sessions
	out["revenue"] = revenue
	out["seat_hours"] = seatHours
	return out, rows.Err()
}
