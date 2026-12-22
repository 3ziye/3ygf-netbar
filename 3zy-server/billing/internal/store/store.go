// Package store implements billing data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"netbar-billing/internal/pricing"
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
CREATE TABLE IF NOT EXISTS pricing_rules (
  id           VARCHAR(64) PRIMARY KEY,
  name         VARCHAR(128) NOT NULL,
  scope        VARCHAR(16) NOT NULL,
  match_value  VARCHAR(64) NOT NULL DEFAULT '',
  hourly_price DOUBLE      NOT NULL,
  daily_cap    DOUBLE      NOT NULL DEFAULT 0,
  priority     INTEGER     NOT NULL DEFAULT 0,
  active       INTEGER     NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS renewals (
  reference  VARCHAR(128) PRIMARY KEY,
  account    VARCHAR(128) NOT NULL,
  amount     DOUBLE      NOT NULL,
  created_at VARCHAR(40) NOT NULL
);
CREATE TABLE IF NOT EXISTS members (
  account    VARCHAR(128) PRIMARY KEY,
  name       VARCHAR(128) NOT NULL DEFAULT '',
  level      VARCHAR(32)  NOT NULL DEFAULT 'normal',
  balance    DOUBLE       NOT NULL DEFAULT 0,
  created_at VARCHAR(40)  NOT NULL,
  updated_at VARCHAR(40)  NOT NULL
);
CREATE TABLE IF NOT EXISTS identity_logs (
  id         VARCHAR(64)  PRIMARY KEY,
  machine_id VARCHAR(64)  NOT NULL DEFAULT '',
  account    VARCHAR(128) NOT NULL,
  real_name  VARCHAR(128) NOT NULL DEFAULT '',
  id_masked  VARCHAR(32)  NOT NULL DEFAULT '',
  verified   INTEGER      NOT NULL DEFAULT 1,
  created_at VARCHAR(40)  NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_identity_machine ON identity_logs(machine_id, created_at);
`

const defaultRuleID = "rule-standard"

// Session is one check-in session, with balance and remaining seconds computed in real time.
type Session struct {
	ID               string  `json:"session_id"`
	MachineID        string  `json:"machine_id"`
	Account          string  `json:"account"`
	Status           string  `json:"status"`
	StartAt          string  `json:"start_at"`
	EndAt            string  `json:"end_at,omitempty"`
	HourlyPrice      float64 `json:"hourly_price"`
	InitialBalance   float64 `json:"initial_balance"`
	Charged          float64 `json:"charged"`
	RemainingSeconds int     `json:"remaining_seconds"`
	MemberLevel      string  `json:"member_level,omitempty"`
	RoomType         string  `json:"room_type,omitempty"`
	RateRuleID       string  `json:"rate_rule_id,omitempty"`
	FromMachineID    string  `json:"from_machine_id,omitempty"`
	cap              float64
}

// sessionColumns is shared by all session reads (including old databases upgraded below).
const sessionColumns = `id, machine_id, account, status, start_at, end_at, hourly_price,
	initial_balance, member_level, room_type, rate_rule_id, daily_cap, from_machine_id`

type rowScanner interface{ Scan(dest ...any) error }

func scanSession(row rowScanner) (*Session, error) {
	var s Session
	var cap float64
	err := row.Scan(&s.ID, &s.MachineID, &s.Account, &s.Status, &s.StartAt, &s.EndAt,
		&s.HourlyPrice, &s.InitialBalance, &s.MemberLevel, &s.RoomType,
		&s.RateRuleID, &cap, &s.FromMachineID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// The cap is part of the locked rate, but only needed by live(); keep it unexported.
	s.cap = cap
	return &s, nil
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
	if _, err := d.Exec(cashierSchema); err != nil {
		d.Close()
		return nil, err
	}
	// Upgrade old databases with the fields needed by rate locking / machine switch.
	if err := db.EnsureColumns(d, driver, "sessions", map[string]string{
		"member_level":    "VARCHAR(32) NOT NULL DEFAULT ''",
		"room_type":       "VARCHAR(32) NOT NULL DEFAULT ''",
		"rate_rule_id":    "VARCHAR(64) NOT NULL DEFAULT ''",
		"daily_cap":       "DOUBLE NOT NULL DEFAULT 0",
		"from_machine_id": "VARCHAR(64) NOT NULL DEFAULT ''",
	}); err != nil {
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

// Checkin starts a session using the default rate.
func (s *Store) Checkin(machineID, account string, balance float64) (*Session, error) {
	return s.CheckinWithRate(machineID, account, balance, RuleSnapshot{}, "")
}

// CheckinWithOptions selects a rate from the pricing rules (time-of-day / member
// tier / private room, with a daily cap) and starts the session with that rate locked.
func (s *Store) CheckinWithOptions(machineID, account string, balance float64, in pricing.Input) (*Session, error) {
	rules, err := s.PricingRules()
	if err != nil {
		return nil, err
	}
	defaultPrice := s.defaultPrice()
	if chosen, ok := pricing.Select(rules, in); ok {
		return s.CheckinWithRate(machineID, account, balance, RuleSnapshot{
			Price: chosen.HourlyPrice, Cap: chosen.DailyCap, RuleID: chosen.ID,
		}, accountContext(in))
	}
	return s.CheckinWithRate(machineID, account, balance, RuleSnapshot{Price: defaultPrice}, accountContext(in))
}

func accountContext(in pricing.Input) string {
	if strings.TrimSpace(in.MemberLevel) == "" {
		return ""
	}
	return in.MemberLevel
}

// RuleSnapshot is the rate locked into a session at check-in.
type RuleSnapshot struct {
	Price  float64
	Cap    float64
	RuleID string
}

// CheckinWithRate inserts a session atomically: the machine-status check and insert
// share a transaction (with SELECT ... FOR UPDATE on MySQL) so two cashiers cannot
// open two active sessions for the same seat at the same time.
func (s *Store) CheckinWithRate(machineID, account string, balance float64, rate RuleSnapshot, memberLevel string) (*Session, error) {
	if rate.Price <= 0 {
		rate.Price = s.defaultPrice()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var existing string
	q := `SELECT id FROM sessions WHERE machine_id=? AND status='active'`
	if s.driver == "mysql" {
		q += ` FOR UPDATE`
	}
	err = tx.QueryRow(q, machineID).Scan(&existing)
	if err == nil {
		return nil, fmt.Errorf("机位 %s 已在上机（会话 %s）", machineID, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	now := time.Now()
	sess := &Session{
		ID:             fmt.Sprintf("BS-%s-%d", machineID, now.UnixMilli()),
		MachineID:      machineID,
		Account:        account,
		Status:         "active",
		StartAt:        now.Format(time.RFC3339),
		HourlyPrice:    rate.Price,
		InitialBalance: balance,
		MemberLevel:    memberLevel,
		RateRuleID:     rate.RuleID,
		cap:            rate.Cap,
	}
	_, err = tx.Exec(`INSERT INTO sessions
		(id, machine_id, account, status, start_at, end_at, hourly_price, initial_balance, charged,
		 member_level, room_type, rate_rule_id, daily_cap, from_machine_id)
		VALUES(?,?,?,?,?,'',?,?,0,?,?,?,?,?)`,
		sess.ID, sess.MachineID, sess.Account, sess.Status, sess.StartAt, sess.HourlyPrice,
		sess.InitialBalance, sess.MemberLevel, "", sess.RateRuleID, rate.Cap, "")
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.live(sess, now)
	return sess, nil
}

// ActiveSession returns the machine's current active session (balance and remaining seconds computed in real time).
func (s *Store) ActiveSession(machineID string) (*Session, error) {
	sess, err := s.loadActive(machineID)
	if err != nil || sess == nil {
		return nil, err
	}
	s.live(sess, time.Now())
	return sess, nil
}

func (s *Store) loadActive(machineID string) (*Session, error) {
	return scanSession(s.db.QueryRow(`SELECT `+sessionColumns+`
		FROM sessions WHERE machine_id=? AND status='active'`, machineID))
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
	sess.Charged = pricing.Charge(hours*3600, pricing.Rule{HourlyPrice: sess.HourlyPrice, DailyCap: sess.cap})
	left := sess.InitialBalance - sess.Charged
	if left < 0 {
		left = 0
	}
	sess.RemainingSeconds = int(left / sess.HourlyPrice * 3600)
}

// ActiveSessions returns all active sessions (for probing / aggregation), each computed in real time.
func (s *Store) ActiveSessions() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT ` + sessionColumns + ` FROM sessions WHERE status='active' ORDER BY start_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	now := time.Now()
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		s.live(sess, now)
		out = append(out, map[string]any{
			"session_id": sess.ID, "machine_id": sess.MachineID, "account": sess.Account,
			"status": sess.Status, "start_at": sess.StartAt, "hourly_price": sess.HourlyPrice,
			"initial_balance": sess.InitialBalance, "charged": sess.Charged,
			"remaining_seconds": sess.RemainingSeconds,
			"member_level":      sess.MemberLevel, "rate_rule_id": sess.RateRuleID,
		})
	}
	return out, rows.Err()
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
	WarnBalance = 5.0 // alert when balance falls below this value
	WarnSeconds = 300 // alert when remaining seconds fall below this value (5 minutes)
)

// Tick is the billing tick: writes one detail row per minute for every active session,
// and raises alerts when balance or remaining time runs low. Returns the number of detail and alert rows written.
func (s *Store) Tick() (int, int, error) {
	rows, err := s.db.Query(`SELECT ` + sessionColumns + ` FROM sessions WHERE status='active' ORDER BY start_at`)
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
		sess, err := scanSession(rows)
		if err != nil {
			rows.Close()
			return 0, 0, err
		}
		s.live(sess, now)
		start, err := time.Parse(time.RFC3339, sess.StartAt)
		if err != nil {
			start = now
		}
		sessions = append(sessions, liveSession{sess: *sess, minute: int(now.Sub(start).Minutes())})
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

// Switch moves an active session to another seat, preserving the locked rate and
// carrying the unused balance over. Both machines are checked and updated in one
// transaction (row locks on MySQL) so a switch cannot strand or double-charge a seat.
func (s *Store) Switch(sessionID, newMachineID string) (*Session, error) {
	if newMachineID == "" {
		return nil, errors.New("new_machine_id 必填")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	lock := ""
	if s.driver == "mysql" {
		lock = ` FOR UPDATE`
	}
	src, err := scanSession(tx.QueryRow(`SELECT `+sessionColumns+` FROM sessions WHERE id=?`+lock, sessionID))
	if err != nil {
		return nil, err
	}
	if src == nil {
		return nil, fmt.Errorf("会话 %s 不存在", sessionID)
	}
	if src.Status != "active" {
		return nil, fmt.Errorf("会话 %s 状态为 %s，不能换机", sessionID, src.Status)
	}
	if src.MachineID == newMachineID {
		return nil, errors.New("目标机位与当前机位相同")
	}
	dst, err := scanSession(tx.QueryRow(`SELECT `+sessionColumns+` FROM sessions WHERE machine_id=? AND status='active'`+lock, newMachineID))
	if err != nil {
		return nil, err
	}
	if dst != nil {
		return nil, fmt.Errorf("目标机位 %s 已在上机（会话 %s）", newMachineID, dst.ID)
	}
	now := time.Now()
	s.live(src, now)
	remaining := round2(src.InitialBalance - src.Charged)
	if remaining <= 0 {
		return nil, fmt.Errorf("会话 %s 余额已耗尽，不能换机", sessionID)
	}
	if _, err := tx.Exec(`UPDATE sessions SET status='ended', end_at=?, charged=? WHERE id=? AND status='active'`,
		now.Format(time.RFC3339), src.Charged, src.ID); err != nil {
		return nil, err
	}
	next := &Session{
		ID:             fmt.Sprintf("BS-%s-%d", newMachineID, now.UnixMilli()),
		MachineID:      newMachineID,
		Account:        src.Account,
		Status:         "active",
		StartAt:        now.Format(time.RFC3339),
		HourlyPrice:    src.HourlyPrice,
		InitialBalance: remaining,
		MemberLevel:    src.MemberLevel,
		RoomType:       src.RoomType,
		RateRuleID:     src.RateRuleID,
		FromMachineID:  src.MachineID,
		cap:            src.cap,
	}
	if _, err := tx.Exec(`INSERT INTO sessions
		(id, machine_id, account, status, start_at, end_at, hourly_price, initial_balance, charged,
		 member_level, room_type, rate_rule_id, daily_cap, from_machine_id)
		VALUES(?,?,?,?,?,'',?,?,0,?,?,?,?,?)`,
		next.ID, next.MachineID, next.Account, next.Status, next.StartAt, next.HourlyPrice,
		next.InitialBalance, next.MemberLevel, next.RoomType, next.RateRuleID, next.cap, next.FromMachineID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
		VALUES(?,?,?,?,?,?)`,
		fmt.Sprintf("T-%d-%s-SW", now.UnixMilli(), src.MachineID), src.ID, src.MachineID,
		"switch_out", -src.Charged, now.Format(time.RFC3339)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.live(next, now)
	return next, nil
}

// Renew extends every active session of an account after a successful member
// top-up. reference is the member transaction ID: replaying the same callback
// (or recharge notification) never extends the session twice.
func (s *Store) Renew(account string, amount float64, reference string) (map[string]any, error) {
	if strings.TrimSpace(account) == "" || amount <= 0 {
		return nil, fmt.Errorf("account 与 amount 必填")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if reference != "" {
		var res sql.Result
		if s.driver == "sqlite" {
			res, err = tx.Exec(`INSERT INTO renewals (reference, account, amount, created_at)
				VALUES(?,?,?,?) ON CONFLICT(reference) DO NOTHING`, reference, account, amount, nowStr())
		} else {
			res, err = tx.Exec(`INSERT IGNORE INTO renewals (reference, account, amount, created_at)
				VALUES(?,?,?,?)`, reference, account, amount, nowStr())
		}
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return map[string]any{"ok": true, "duplicate": true, "extended": int64(0)}, nil
		}
	}
	res, err := tx.Exec(`UPDATE sessions SET initial_balance=initial_balance+?
		WHERE account=? AND status='active'`, amount, account)
	if err != nil {
		return nil, err
	}
	extended, _ := res.RowsAffected()
	if extended > 0 {
		now := nowStr()
		if _, err := tx.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
			SELECT ?, id, machine_id, 'renewal', ?, ? FROM sessions WHERE account=? AND status='active'`,
			fmt.Sprintf("T-%d-RENEW", time.Now().UnixMilli()), amount, now, account); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "duplicate": false, "extended": extended}, nil
}

// ---------------------------------------------------------------- Pricing rules

// PricingRules returns all configured rate rules.
func (s *Store) PricingRules() ([]pricing.Rule, error) {
	rows, err := s.db.Query(`SELECT id, name, scope, match_value, hourly_price, daily_cap, priority, active
		FROM pricing_rules ORDER BY priority DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []pricing.Rule{}
	for rows.Next() {
		var r pricing.Rule
		var active int
		if err := rows.Scan(&r.ID, &r.Name, &r.Scope, &r.Match, &r.HourlyPrice, &r.DailyCap, &r.Priority, &active); err != nil {
			return nil, err
		}
		r.Active = active == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpsertPricingRule creates or updates a rate rule.
func (s *Store) UpsertPricingRule(r pricing.Rule) error {
	active := 0
	if r.Active {
		active = 1
	}
	return db.Upsert(s.db, s.driver, "pricing_rules", "id", r.ID,
		[]string{"name", "scope", "match_value", "hourly_price", "daily_cap", "priority", "active"},
		[]any{r.Name, r.Scope, r.Match, r.HourlyPrice, r.DailyCap, r.Priority, active})
}

// DeletePricingRule removes a rate rule (existing sessions keep their locked price).
func (s *Store) DeletePricingRule(id string) error {
	_, err := s.db.Exec(`DELETE FROM pricing_rules WHERE id=?`, id)
	return err
}

// ---------- Members (member wallet; after shopd was removed, member accounts are consolidated into billing) ----------

func scanMember(row rowScanner) (map[string]any, error) {
	var account, name, level, createdAt string
	var balance float64
	if err := row.Scan(&account, &name, &level, &balance, &createdAt); err != nil {
		return nil, err
	}
	return map[string]any{
		"account": account, "name": name, "level": level, "balance": balance, "created_at": createdAt,
	}, nil
}

const memberColumns = `account, name, level, balance, created_at`

// UpsertMember creates or updates a member (opening a card / modifying info).
func (s *Store) UpsertMember(account, name, level string) (map[string]any, error) {
	now := nowStr()
	if level == "" {
		level = "normal"
	}
	var err error
	if s.driver == "mysql" {
		_, err = s.db.Exec(`INSERT INTO members (account, name, level, balance, created_at, updated_at)
			VALUES(?,?,?,?,?,?)
			ON DUPLICATE KEY UPDATE name=VALUES(name), level=VALUES(level), updated_at=VALUES(updated_at)`,
			account, name, level, 0, now, now)
	} else {
		_, err = s.db.Exec(`INSERT INTO members (account, name, level, balance, created_at, updated_at)
			VALUES(?,?,?,?,?,?)
			ON CONFLICT(account) DO UPDATE SET name=excluded.name, level=excluded.level, updated_at=excluded.updated_at`,
			account, name, level, 0, now, now)
	}
	if err != nil {
		return nil, err
	}
	return s.Member(account)
}

// Member queries one member.
func (s *Store) Member(account string) (map[string]any, error) {
	m, err := scanMember(s.db.QueryRow(`SELECT `+memberColumns+` FROM members WHERE account=?`, account))
	if err != nil {
		return nil, fmt.Errorf("member %s does not exist", account)
	}
	return m, nil
}

// ---------- Real-name verification records (after auditd was removed; public-security identity integration goes into billing) ----------

// SaveIdentity archives a real-name verification result (only the masked ID number is stored).
func (s *Store) SaveIdentity(machineID, account, realName, idMasked string, verified bool) (map[string]any, error) {
	id := fmt.Sprintf("I-%d", time.Now().UnixNano())
	v := 0
	if verified {
		v = 1
	}
	if _, err := s.db.Exec(`INSERT INTO identity_logs (id, machine_id, account, real_name, id_masked, verified, created_at)
		VALUES(?,?,?,?,?,?,?)`, id, machineID, account, realName, idMasked, v, nowStr()); err != nil {
		return nil, err
	}
	return map[string]any{
		"id": id, "machine_id": machineID, "account": account,
		"real_name": realName, "id_masked": idMasked, "verified": verified, "created_at": nowStr(),
	}, nil
}

// IdentityLogs queries real-name verification records by machine (all records when empty).
func (s *Store) IdentityLogs(machineID string) ([]map[string]any, error) {
	q := `SELECT id, machine_id, account, real_name, id_masked, verified, created_at FROM identity_logs`
	var rows *sql.Rows
	var err error
	if machineID == "" {
		rows, err = s.db.Query(q + ` ORDER BY created_at DESC LIMIT 200`)
	} else {
		rows, err = s.db.Query(q+` WHERE machine_id=? ORDER BY created_at DESC LIMIT 200`, machineID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, account, realName, idMasked, createdAt string
		var verified int
		if err := rows.Scan(&id, &mid, &account, &realName, &idMasked, &verified, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "account": account, "real_name": realName,
			"id_masked": idMasked, "verified": verified == 1, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}
