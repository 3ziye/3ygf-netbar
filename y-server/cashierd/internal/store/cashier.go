package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"netbar-common/repo"
)

// cashierSchema holds P1 front-desk tables: orders, member ledger, deposits,
// credit settlements and cashier shifts. They live in cashierd so every cashier
// terminal shares one source of truth; cashierd only keeps its operation log.
const cashierSchema = `
CREATE TABLE IF NOT EXISTS orders (
  id              VARCHAR(64)  PRIMARY KEY,
  shift_id        VARCHAR(64)  NOT NULL DEFAULT '',
  kind            VARCHAR(32)  NOT NULL,
  machine_id      VARCHAR(64)  NOT NULL DEFAULT '',
  account         VARCHAR(128) NOT NULL DEFAULT '',
  session_id      VARCHAR(64)  NOT NULL DEFAULT '',
  amount          DOUBLE       NOT NULL DEFAULT 0,
  bonus           DOUBLE       NOT NULL DEFAULT 0,
  discount        DOUBLE       NOT NULL DEFAULT 0,
  payable         DOUBLE       NOT NULL DEFAULT 0,
  paid            DOUBLE       NOT NULL DEFAULT 0,
  credit          DOUBLE       NOT NULL DEFAULT 0,
  payment_method  VARCHAR(32)  NOT NULL DEFAULT '',
  status          VARCHAR(24)  NOT NULL DEFAULT 'paid',
  operator        VARCHAR(64)  NOT NULL DEFAULT '',
  memo            VARCHAR(255) NOT NULL DEFAULT '',
  refund_of       VARCHAR(64)  NOT NULL DEFAULT '',
  refunded_amount DOUBLE       NOT NULL DEFAULT 0,
  created_at      VARCHAR(40)  NOT NULL,
  updated_at      VARCHAR(40)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_orders_created ON orders(created_at);
CREATE INDEX IF NOT EXISTS idx_orders_shift ON orders(shift_id);
CREATE INDEX IF NOT EXISTS idx_orders_account ON orders(account);
CREATE TABLE IF NOT EXISTS member_ledger (
  id            VARCHAR(64)  PRIMARY KEY,
  account       VARCHAR(128) NOT NULL,
  kind          VARCHAR(32)  NOT NULL,
  amount        DOUBLE       NOT NULL,
  balance_after DOUBLE       NOT NULL,
  memo          VARCHAR(255) NOT NULL DEFAULT '',
  operator      VARCHAR(64)  NOT NULL DEFAULT '',
  created_at    VARCHAR(40)  NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledger_account ON member_ledger(account, created_at);
CREATE TABLE IF NOT EXISTS deposits (
  id             VARCHAR(64)  PRIMARY KEY,
  machine_id     VARCHAR(64)  NOT NULL,
  account        VARCHAR(128) NOT NULL DEFAULT '',
  amount         DOUBLE       NOT NULL,
  refunded       DOUBLE       NOT NULL DEFAULT 0,
  status         VARCHAR(16)  NOT NULL DEFAULT 'open',
  payment_method VARCHAR(32)  NOT NULL DEFAULT 'cash',
  operator       VARCHAR(64)  NOT NULL DEFAULT '',
  memo           VARCHAR(255) NOT NULL DEFAULT '',
  shift_id       VARCHAR(64)  NOT NULL DEFAULT '',
  created_at     VARCHAR(40)  NOT NULL,
  closed_at      VARCHAR(40)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_deposits_machine ON deposits(machine_id, status);
CREATE TABLE IF NOT EXISTS order_settlements (
  id             VARCHAR(64) PRIMARY KEY,
  order_id       VARCHAR(64) NOT NULL,
  amount         DOUBLE      NOT NULL,
  payment_method VARCHAR(32) NOT NULL,
  operator       VARCHAR(64) NOT NULL DEFAULT '',
  shift_id       VARCHAR(64) NOT NULL DEFAULT '',
  created_at     VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_settlements_order ON order_settlements(order_id);
CREATE TABLE IF NOT EXISTS shifts (
  id           VARCHAR(64)  PRIMARY KEY,
  operator     VARCHAR(64)  NOT NULL DEFAULT '',
  opened_at    VARCHAR(40)  NOT NULL,
  opening_cash DOUBLE       NOT NULL DEFAULT 0,
  closed_at    VARCHAR(40)  NOT NULL DEFAULT '',
  closing_cash DOUBLE       NOT NULL DEFAULT 0,
  note         VARCHAR(255) NOT NULL DEFAULT '',
  status       VARCHAR(16)  NOT NULL DEFAULT 'open'
);
CREATE INDEX IF NOT EXISTS idx_shifts_opened ON shifts(opened_at);
`

// PaymentMethods are the accepted settlement channels.
var PaymentMethods = map[string]bool{
	"balance": true, "cash": true, "wechat": true, "alipay": true, "bank": true,
}

func normalizePaymentMethod(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	if m == "" {
		return "cash"
	}
	if !PaymentMethods[m] {
		return m // validated by caller
	}
	return m
}

func validPaymentMethod(m string) bool { return PaymentMethods[m] }

// CheckoutOptions carries optional settlement details for a checkout order.
type CheckoutOptions struct {
	PaymentMethod string
	Discount      float64
	Credit        float64
	Memo          string
	Operator      string
}

var idSeq uint64

func genID(prefix string) string {
	n := atomic.AddUint64(&idSeq, 1)
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), n)
}

// currentShiftID returns the open shift id using the given queryer, or "".
func currentShiftID(q interface {
	QueryRow(string, ...any) *sql.Row
}) string {
	var id string
	if err := q.QueryRow(`SELECT id FROM shifts WHERE status='open' ORDER BY opened_at DESC LIMIT 1`).Scan(&id); err != nil {
		return ""
	}
	return id
}

// RechargeWithOptions tops up a member's balance (with optional bonus), writes
// the ledger entry and records a recharge order.
func (s *Store) RechargeWithOptions(account string, amount, bonus float64, paymentMethod, memo, operator string) (map[string]any, error) {
	if strings.TrimSpace(account) == "" || amount <= 0 {
		return nil, fmt.Errorf("account 与 amount 必填")
	}
	if bonus < 0 {
		return nil, fmt.Errorf("赠送金额不能为负")
	}
	paymentMethod = normalizePaymentMethod(paymentMethod)
	if !validPaymentMethod(paymentMethod) {
		return nil, fmt.Errorf("不支持的支付方式: %s", paymentMethod)
	}
	if memo == "" {
		memo = "前台充值"
	}
	if operator == "" {
		operator = "cashier"
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var acc, name, level string
	var bal float64
	err = tx.QueryRow(`SELECT account, name, level, balance FROM members WHERE account=?`, account).
		Scan(&acc, &name, &level, &bal)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("member %s does not exist", account)
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	nowRFC := now.Format(time.RFC3339)
	total := round2(amount + bonus)
	newBal := round2(bal + total)
	if _, err := tx.Exec(`UPDATE members SET balance=?, updated_at=? WHERE account=?`, newBal, nowRFC, account); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO member_ledger (id, account, kind, amount, balance_after, memo, operator, created_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		genID("L"), account, "recharge", amount, round2(bal+amount), memo, operator, nowRFC); err != nil {
		return nil, err
	}
	if bonus > 0 {
		if _, err := tx.Exec(`INSERT INTO member_ledger (id, account, kind, amount, balance_after, memo, operator, created_at)
			VALUES(?,?,?,?,?,?,?,?)`,
			genID("L"), account, "bonus", bonus, newBal, "充值赠送", operator, nowRFC); err != nil {
			return nil, err
		}
	}
	reference := fmt.Sprintf("R-%d", now.UnixNano())
	if _, err := tx.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
		VALUES(?,?,?,?,?,?)`, reference, "", "", "recharge", amount, nowRFC); err != nil {
		return nil, err
	}
	shiftID := currentShiftID(tx)
	oid := genID("O")
	if _, err := tx.Exec(`INSERT INTO orders
		(id, shift_id, kind, machine_id, account, session_id, amount, bonus, discount, payable, paid, credit,
		 payment_method, status, operator, memo, refund_of, refunded_amount, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		oid, shiftID, "recharge", "", account, "", amount, bonus, 0, amount, amount, 0,
		paymentMethod, "paid", operator, memo, "", 0, nowRFC, nowRFC); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	m, err := s.Member(account)
	if err != nil {
		return nil, err
	}
	m["reference"] = reference
	m["order_id"] = oid
	return m, nil
}

// ConsumeDeduct deducts balance with ledger + transaction (used by the billing consume endpoint).
func (s *Store) Consume(account string, amount float64, memo string) (map[string]any, error) {
	return s.consumeWithOperator(account, amount, memo, "cashier")
}

func (s *Store) consumeWithOperator(account string, amount float64, memo, operator string) (map[string]any, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("deduction amount must be greater than 0")
	}
	err := repo.New(s).WithTx(context.Background(), func(tx *sql.Tx) error {
		var bal float64
		if err := tx.QueryRow(`SELECT balance FROM members WHERE account=?`, account).Scan(&bal); err != nil {
			return fmt.Errorf("member %s does not exist", account)
		}
		if bal+0.0001 < amount {
			return fmt.Errorf("insufficient balance")
		}
		now := time.Now().Format(time.RFC3339)
		newBal := round2(bal - amount)
		if _, err := tx.Exec(`UPDATE members SET balance=?, updated_at=? WHERE account=?`, newBal, now, account); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO member_ledger (id, account, kind, amount, balance_after, memo, operator, created_at)
			VALUES(?,?,?,?,?,?,?,?)`, genID("L"), account, "consume", -amount, newBal, memo, operator, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
			VALUES(?,?,?,?,?,?)`, fmt.Sprintf("C-%d", time.Now().UnixNano()), "", "", "consume", -amount, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Member(account)
}

func addLedgerTx(tx *sql.Tx, account, kind string, amount, balanceAfter float64, memo, operator, now string) error {
	_, err := tx.Exec(`INSERT INTO member_ledger (id, account, kind, amount, balance_after, memo, operator, created_at)
		VALUES(?,?,?,?,?,?,?,?)`, genID("L"), account, kind, amount, round2(balanceAfter), memo, operator, now)
	return err
}

// adjustMemberTx changes a member's balance and records a ledger entry.
func adjustMemberTx(tx *sql.Tx, account string, delta float64, kind, memo, operator, now string) (float64, error) {
	var bal float64
	if err := tx.QueryRow(`SELECT balance FROM members WHERE account=?`, account).Scan(&bal); err != nil {
		return 0, fmt.Errorf("member %s does not exist", account)
	}
	if delta < 0 && bal+0.0001 < -delta {
		return 0, fmt.Errorf("会员 %s 余额不足", account)
	}
	newBal := round2(bal + delta)
	if _, err := tx.Exec(`UPDATE members SET balance=?, updated_at=? WHERE account=?`, newBal, now, account); err != nil {
		return 0, err
	}
	if err := addLedgerTx(tx, account, kind, delta, newBal, memo, operator, now); err != nil {
		return 0, err
	}
	return newBal, nil
}

// Checkout ends a session and writes the transaction record (legacy signature).
func (s *Store) Checkout(sessionID string) (*Session, error) {
	sess, _, _, err := s.CheckoutWithOptions(sessionID, CheckoutOptions{})
	return sess, err
}

// CheckoutWithOptions settles a session: ends it, applies discount/credit, records a
// checkout order and refunds all open deposits for the seat in the same transaction.
func (s *Store) CheckoutWithOptions(sessionID string, opt CheckoutOptions) (*Session, map[string]any, float64, error) {
	if opt.Discount < 0 {
		return nil, nil, 0, fmt.Errorf("减免金额不能为负")
	}
	if opt.Credit < 0 {
		return nil, nil, 0, fmt.Errorf("挂账金额不能为负")
	}
	pm := strings.ToLower(strings.TrimSpace(opt.PaymentMethod))
	if pm == "" {
		pm = "balance"
	}
	if !validPaymentMethod(pm) {
		return nil, nil, 0, fmt.Errorf("不支持的支付方式: %s", pm)
	}
	if opt.Operator == "" {
		opt.Operator = "cashier"
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return nil, nil, 0, err
	}
	defer tx.Rollback()
	q := `SELECT ` + sessionColumns + ` FROM sessions WHERE id=?`
	if s.Driver() == "mysql" {
		q += ` FOR UPDATE`
	}
	sess, err := scanSession(tx.QueryRow(q, sessionID))
	if err != nil {
		return nil, nil, 0, err
	}
	if sess == nil {
		return nil, nil, 0, fmt.Errorf("会话 %s 不存在", sessionID)
	}
	if sess.Status != "active" {
		return nil, nil, 0, fmt.Errorf("会话 %s 状态为 %s，不能重复结算", sessionID, sess.Status)
	}
	end := time.Now()
	s.live(sess, end)
	now := end.Format(time.RFC3339)
	charged := round2(sess.Charged)
	if opt.Discount > charged+0.0001 {
		return nil, nil, 0, fmt.Errorf("减免金额 %.2f 超过消费金额 %.2f", opt.Discount, charged)
	}
	discount := round2(opt.Discount)
	payable := round2(charged - discount)
	if payable < 0 {
		payable = 0
	}
	if opt.Credit > payable+0.0001 {
		return nil, nil, 0, fmt.Errorf("挂账金额 %.2f 超过应付金额 %.2f", opt.Credit, payable)
	}
	credit := round2(opt.Credit)
	paid := round2(payable - credit)
	status := "paid"
	if payable > 0 && credit >= payable-0.0001 {
		status = "credit"
	} else if credit > 0 {
		status = "partial"
	}
	sess.Status = "ended"
	sess.EndAt = now
	if _, err := tx.Exec(`UPDATE sessions SET status='ended', end_at=?, charged=? WHERE id=? AND status='active'`,
		sess.EndAt, sess.Charged, sess.ID); err != nil {
		return nil, nil, 0, err
	}
	if _, err := tx.Exec(`INSERT INTO transactions (id, session_id, machine_id, kind, amount, created_at)
		VALUES(?,?,?,?,?,?)`,
		fmt.Sprintf("T-%d-%s", end.UnixMilli(), sess.MachineID), sess.ID, sess.MachineID,
		"checkout", sess.Charged, now); err != nil {
		return nil, nil, 0, err
	}
	// Auto-refund open deposits for this seat.
	rows, err := tx.Query(`SELECT id, amount, refunded FROM deposits WHERE machine_id=? AND status='open'`, sess.MachineID)
	if err != nil {
		return nil, nil, 0, err
	}
	type dep struct {
		id       string
		amount   float64
		refunded float64
	}
	var deps []dep
	for rows.Next() {
		var d dep
		if err := rows.Scan(&d.id, &d.amount, &d.refunded); err != nil {
			rows.Close()
			return nil, nil, 0, err
		}
		deps = append(deps, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, 0, err
	}
	rows.Close()
	var depositRefunded float64
	for _, d := range deps {
		depositRefunded += d.amount - d.refunded
		if _, err := tx.Exec(`UPDATE deposits SET refunded=amount, status='closed', closed_at=? WHERE id=?`, now, d.id); err != nil {
			return nil, nil, 0, err
		}
	}
	depositRefunded = round2(depositRefunded)
	shiftID := currentShiftID(tx)
	oid := genID("O")
	if _, err := tx.Exec(`INSERT INTO orders
		(id, shift_id, kind, machine_id, account, session_id, amount, bonus, discount, payable, paid, credit,
		 payment_method, status, operator, memo, refund_of, refunded_amount, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		oid, shiftID, "checkout", sess.MachineID, sess.Account, sess.ID, charged, 0, discount, payable, paid, credit,
		pm, status, opt.Operator, opt.Memo, "", 0, now, now); err != nil {
		return nil, nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, 0, err
	}
	order, _ := s.Order(oid)
	return sess, order, depositRefunded, nil
}

// ---------------------------------------------------------------- Orders

const orderColumns = `id, shift_id, kind, machine_id, account, session_id, amount, bonus,
	discount, payable, paid, credit, payment_method, status, operator, memo, refund_of,
	refunded_amount, created_at, updated_at`

type orderScan struct {
	ID, ShiftID, Kind, MachineID, Account, SessionID string
	Amount, Bonus, Discount, Payable, Paid, Credit   float64
	PaymentMethod, Status, Operator, Memo            string
	RefundOf                                         string
	RefundedAmount                                   float64
	CreatedAt, UpdatedAt                             string
}

func scanOrder(row rowScanner) (*orderScan, error) {
	var o orderScan
	err := row.Scan(&o.ID, &o.ShiftID, &o.Kind, &o.MachineID, &o.Account, &o.SessionID,
		&o.Amount, &o.Bonus, &o.Discount, &o.Payable, &o.Paid, &o.Credit,
		&o.PaymentMethod, &o.Status, &o.Operator, &o.Memo, &o.RefundOf,
		&o.RefundedAmount, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (o *orderScan) mapVal() map[string]any {
	return map[string]any{
		"id": o.ID, "shift_id": o.ShiftID, "kind": o.Kind, "machine_id": o.MachineID,
		"account": o.Account, "session_id": o.SessionID, "amount": o.Amount, "bonus": o.Bonus,
		"discount": o.Discount, "payable": o.Payable, "paid": o.Paid, "credit": o.Credit,
		"payment_method": o.PaymentMethod, "status": o.Status, "operator": o.Operator,
		"memo": o.Memo, "refund_of": o.RefundOf, "refunded_amount": o.RefundedAmount,
		"created_at": o.CreatedAt, "updated_at": o.UpdatedAt,
	}
}

// Order loads one order.
func (s *Store) Order(id string) (map[string]any, error) {
	o, err := scanOrder(s.DB().QueryRow(`SELECT `+orderColumns+` FROM orders WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, fmt.Errorf("订单 %s 不存在", id)
	}
	return o.mapVal(), nil
}

// Orders lists orders with optional filters, newest first (max 200).
func (s *Store) Orders(kind, status, account, machineID, shiftID, date string) ([]map[string]any, error) {
	q := `SELECT ` + orderColumns + ` FROM orders`
	var conds []string
	var args []any
	add := func(c string, v any) { conds = append(conds, c); args = append(args, v) }
	if kind != "" {
		add(`kind=?`, kind)
	}
	if status != "" {
		add(`status=?`, status)
	}
	if account != "" {
		add(`account LIKE ?`, "%"+account+"%")
	}
	if machineID != "" {
		add(`machine_id=?`, machineID)
	}
	if shiftID != "" {
		add(`shift_id=?`, shiftID)
	}
	if date != "" {
		add(`created_at LIKE ?`, date+"%")
	}
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, " AND ")
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT 200`
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o.mapVal())
	}
	return out, rows.Err()
}

// RefundOrder refunds part or all of a paid order. Recharge refunds deduct the
// member wallet; checkout/consume balance refunds return money to the wallet.
func (s *Store) RefundOrder(orderID string, amount float64, reason, paymentMethod, operator string) (map[string]any, error) {
	if strings.TrimSpace(orderID) == "" {
		return nil, fmt.Errorf("订单号必填")
	}
	if operator == "" {
		operator = "cashier"
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := `SELECT ` + orderColumns + ` FROM orders WHERE id=?`
	if s.Driver() == "mysql" {
		q += ` FOR UPDATE`
	}
	o, err := scanOrder(tx.QueryRow(q, orderID))
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, fmt.Errorf("订单 %s 不存在", orderID)
	}
	if o.Kind == "refund" {
		return nil, fmt.Errorf("退款订单不能再退款")
	}
	refundable := round2(o.Paid - o.RefundedAmount)
	if amount <= 0 {
		amount = refundable
	}
	if amount <= 0 {
		return nil, fmt.Errorf("该订单无可退金额")
	}
	if amount > refundable+0.0001 {
		return nil, fmt.Errorf("退款金额 %.2f 超过可退金额 %.2f", amount, refundable)
	}
	amount = round2(amount)
	now := time.Now().Format(time.RFC3339)
	// Wallet adjustments.
	if o.Account != "" && o.Account != "guest" {
		switch {
		case o.Kind == "recharge":
			if _, err := adjustMemberTx(tx, o.Account, -amount, "recharge_refund", "充值退款: "+reason, operator, now); err != nil {
				return nil, err
			}
		case o.PaymentMethod == "balance":
			if _, err := adjustMemberTx(tx, o.Account, amount, o.Kind+"_refund", "订单退款: "+reason, operator, now); err != nil {
				return nil, err
			}
		}
	}
	// Refund settlement channel: default to original; balance-originated refunds return to balance.
	refundPM := strings.ToLower(strings.TrimSpace(paymentMethod))
	if refundPM == "" {
		refundPM = o.PaymentMethod
	}
	if refundPM == "balance" && o.Kind == "recharge" {
		// Top-up refund goes back out via the original channel by default.
		refundPM = "cash"
	}
	if !validPaymentMethod(refundPM) {
		return nil, fmt.Errorf("不支持的支付方式: %s", refundPM)
	}
	newRefunded := round2(o.RefundedAmount + amount)
	newStatus := o.Status
	if newRefunded >= o.Paid-0.0001 {
		newStatus = "refunded"
	} else {
		newStatus = "partially_refunded"
	}
	if _, err := tx.Exec(`UPDATE orders SET refunded_amount=?, status=?, updated_at=? WHERE id=?`,
		newRefunded, newStatus, now, o.ID); err != nil {
		return nil, err
	}
	shiftID := currentShiftID(tx)
	rid := genID("O")
	memo := "退款"
	if reason != "" {
		memo = "退款: " + reason
	}
	if _, err := tx.Exec(`INSERT INTO orders
		(id, shift_id, kind, machine_id, account, session_id, amount, bonus, discount, payable, paid, credit,
		 payment_method, status, operator, memo, refund_of, refunded_amount, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rid, shiftID, "refund", o.MachineID, o.Account, o.SessionID, amount, 0, 0, amount, amount, 0,
		refundPM, "paid", operator, memo, o.ID, 0, now, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	updated, _ := s.Order(o.ID)
	refundOrder, _ := s.Order(rid)
	return map[string]any{"ok": true, "order": updated, "refund": refundOrder}, nil
}

// SettleOrder collects outstanding credit on an order (or part of it).
func (s *Store) SettleOrder(orderID string, amount float64, paymentMethod, operator string) (map[string]any, error) {
	if operator == "" {
		operator = "cashier"
	}
	pm := normalizePaymentMethod(paymentMethod)
	if !validPaymentMethod(pm) {
		return nil, fmt.Errorf("不支持的支付方式: %s", pm)
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := `SELECT ` + orderColumns + ` FROM orders WHERE id=?`
	if s.Driver() == "mysql" {
		q += ` FOR UPDATE`
	}
	o, err := scanOrder(tx.QueryRow(q, orderID))
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, fmt.Errorf("订单 %s 不存在", orderID)
	}
	if o.Credit <= 0.0001 {
		return nil, fmt.Errorf("订单 %s 没有未结挂账", orderID)
	}
	if amount <= 0 {
		amount = o.Credit
	}
	if amount > o.Credit+0.0001 {
		return nil, fmt.Errorf("收款金额 %.2f 超过挂账金额 %.2f", amount, o.Credit)
	}
	amount = round2(amount)
	now := time.Now().Format(time.RFC3339)
	if pm == "balance" && o.Account != "" && o.Account != "guest" {
		if _, err := adjustMemberTx(tx, o.Account, -amount, "credit_settle", "挂账收款 "+o.ID, operator, now); err != nil {
			return nil, err
		}
	}
	newPaid := round2(o.Paid + amount)
	newCredit := round2(o.Credit - amount)
	status := "partial"
	if newCredit <= 0.0001 {
		newCredit = 0
		status = "paid"
	} else if newPaid <= 0.0001 {
		status = "credit"
	}
	if _, err := tx.Exec(`UPDATE orders SET paid=?, credit=?, status=?, updated_at=? WHERE id=?`,
		newPaid, newCredit, status, now, o.ID); err != nil {
		return nil, err
	}
	shiftID := currentShiftID(tx)
	sid := genID("ST")
	if _, err := tx.Exec(`INSERT INTO order_settlements (id, order_id, amount, payment_method, operator, shift_id, created_at)
		VALUES(?,?,?,?,?,?,?)`, sid, o.ID, amount, pm, operator, shiftID, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	updated, _ := s.Order(o.ID)
	return map[string]any{"ok": true, "order": updated, "settlement": map[string]any{
		"id": sid, "order_id": o.ID, "amount": amount, "payment_method": pm,
		"operator": operator, "shift_id": shiftID, "created_at": now,
	}}, nil
}

// ---------------------------------------------------------------- Deposits

// CreateDeposit records a deposit collected for a machine/account.
func (s *Store) CreateDeposit(machineID, account string, amount float64, paymentMethod, memo, operator string) (map[string]any, error) {
	if strings.TrimSpace(machineID) == "" || amount <= 0 {
		return nil, fmt.Errorf("machine_id 与 amount 必填")
	}
	pm := normalizePaymentMethod(paymentMethod)
	if !validPaymentMethod(pm) {
		return nil, fmt.Errorf("不支持的支付方式: %s", pm)
	}
	if operator == "" {
		operator = "cashier"
	}
	now := time.Now().Format(time.RFC3339)
	id := genID("D")
	shiftID := currentShiftID(s.DB())
	_, err := s.DB().Exec(`INSERT INTO deposits
		(id, machine_id, account, amount, refunded, status, payment_method, operator, memo, shift_id, created_at, closed_at)
		VALUES(?,?,?,?,0,'open',?,?,?,?,?,'')`,
		id, machineID, account, amount, pm, operator, memo, shiftID, now)
	if err != nil {
		return nil, err
	}
	return s.depositByID(id)
}

func (s *Store) depositByID(id string) (map[string]any, error) {
	var did, mid, account, status, pm, operator, memo, shiftID, createdAt, closedAt string
	var amount, refunded float64
	err := s.DB().QueryRow(`SELECT id, machine_id, account, amount, refunded, status, payment_method,
		operator, memo, shift_id, created_at, closed_at FROM deposits WHERE id=?`, id).
		Scan(&did, &mid, &account, &amount, &refunded, &status, &pm, &operator, &memo, &shiftID, &createdAt, &closedAt)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": did, "machine_id": mid, "account": account, "amount": amount, "refunded": refunded,
		"remaining": round2(amount - refunded), "status": status, "payment_method": pm,
		"operator": operator, "memo": memo, "shift_id": shiftID,
		"created_at": createdAt, "closed_at": closedAt,
	}, nil
}

// Deposits lists deposits, optionally filtered by status and machine.
func (s *Store) Deposits(status, machineID string) ([]map[string]any, error) {
	q := `SELECT id, machine_id, account, amount, refunded, status, payment_method,
		operator, memo, shift_id, created_at, closed_at FROM deposits`
	var conds []string
	var args []any
	if status != "" {
		conds = append(conds, `status=?`)
		args = append(args, status)
	}
	if machineID != "" {
		conds = append(conds, `machine_id=?`)
		args = append(args, machineID)
	}
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, " AND ")
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT 200`
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var did, mid, account, status, pm, operator, memo, shiftID, createdAt, closedAt string
		var amount, refunded float64
		if err := rows.Scan(&did, &mid, &account, &amount, &refunded, &status, &pm, &operator,
			&memo, &shiftID, &createdAt, &closedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": did, "machine_id": mid, "account": account, "amount": amount, "refunded": refunded,
			"remaining": round2(amount - refunded), "status": status, "payment_method": pm,
			"operator": operator, "memo": memo, "shift_id": shiftID,
			"created_at": createdAt, "closed_at": closedAt,
		})
	}
	return out, rows.Err()
}

// RefundDeposit refunds part or all of an open deposit.
func (s *Store) RefundDeposit(id string, amount float64, operator, memo string) (map[string]any, error) {
	if amount < 0 {
		return nil, fmt.Errorf("退款金额不能为负")
	}
	if operator == "" {
		operator = "cashier"
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := `SELECT amount, refunded, status FROM deposits WHERE id=?`
	if s.Driver() == "mysql" {
		q += ` FOR UPDATE`
	}
	var total, refunded float64
	var status string
	if err := tx.QueryRow(q, id).Scan(&total, &refunded, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("押金记录 %s 不存在", id)
		}
		return nil, err
	}
	if status != "open" {
		return nil, fmt.Errorf("押金 %s 已结清", id)
	}
	remaining := round2(total - refunded)
	if amount <= 0 {
		amount = remaining
	}
	if amount > remaining+0.0001 {
		return nil, fmt.Errorf("退还金额 %.2f 超过剩余押金 %.2f", amount, remaining)
	}
	amount = round2(amount)
	newRefunded := round2(refunded + amount)
	now := time.Now().Format(time.RFC3339)
	if newRefunded >= total-0.0001 {
		if _, err := tx.Exec(`UPDATE deposits SET refunded=?, status='closed', closed_at=?, operator=? WHERE id=?`,
			newRefunded, now, operator, id); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE deposits SET refunded=?, operator=? WHERE id=?`, newRefunded, operator, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	d, err := s.depositByID(id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "deposit": d, "refunded_now": amount, "memo": memo}, nil
}

// ---------------------------------------------------------------- Shifts

// OpenShift starts a new cashier shift; only one open shift is allowed.
func (s *Store) OpenShift(operator string, openingCash float64) (map[string]any, error) {
	if openingCash < 0 {
		return nil, fmt.Errorf("备用金不能为负")
	}
	if operator == "" {
		operator = "cashier"
	}
	if cur := currentShiftID(s.DB()); cur != "" {
		return nil, fmt.Errorf("已有未交班的班次 %s", cur)
	}
	now := time.Now().Format(time.RFC3339)
	id := genID("SH")
	if _, err := s.DB().Exec(`INSERT INTO shifts (id, operator, opened_at, opening_cash, closed_at, closing_cash, note, status)
		VALUES(?,?,?,?,'',0,'','open')`, id, operator, now, openingCash); err != nil {
		return nil, err
	}
	return s.CurrentShift()
}

func (s *Store) shiftByID(id string) (map[string]any, error) {
	var sid, operator, openedAt, closedAt, note, status string
	var openingCash, closingCash float64
	err := s.DB().QueryRow(`SELECT id, operator, opened_at, opening_cash, closed_at, closing_cash, note, status
		FROM shifts WHERE id=?`, id).Scan(&sid, &operator, &openedAt, &openingCash, &closedAt, &closingCash, &note, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": sid, "operator": operator, "opened_at": openedAt, "opening_cash": openingCash,
		"closed_at": closedAt, "closing_cash": closingCash, "note": note, "status": status,
	}, nil
}

// CurrentShift returns the open shift with its live summary, or nil when none.
func (s *Store) CurrentShift() (map[string]any, error) {
	var id string
	err := s.DB().QueryRow(`SELECT id FROM shifts WHERE status='open' ORDER BY opened_at DESC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sh, err := s.shiftByID(id)
	if err != nil || sh == nil {
		return nil, err
	}
	summary, err := s.summarizeShiftOpen(id, sh)
	if err != nil {
		return nil, err
	}
	sh["summary"] = summary
	return sh, nil
}

// CloseShift closes an open shift and returns it with its final summary.
func (s *Store) CloseShift(id string, closingCash float64, note, operator string) (map[string]any, error) {
	if closingCash < 0 {
		return nil, fmt.Errorf("实收现金不能为负")
	}
	sh, err := s.shiftByID(id)
	if err != nil {
		return nil, err
	}
	if sh == nil {
		return nil, fmt.Errorf("班次 %s 不存在", id)
	}
	if sh["status"] != "open" {
		return nil, fmt.Errorf("班次 %s 已交班", id)
	}
	now := time.Now().Format(time.RFC3339)
	if operator == "" {
		operator, _ = sh["operator"].(string)
	}
	opening, _ := sh["opening_cash"].(float64)
	if _, err := s.DB().Exec(`UPDATE shifts SET closed_at=?, closing_cash=?, note=?, status='closed', operator=? WHERE id=? AND status='open'`,
		now, closingCash, note, operator, id); err != nil {
		return nil, err
	}
	closed, err := s.shiftByID(id)
	if err != nil || closed == nil {
		return nil, err
	}
	summary, err := s.summarizeShiftOpen(id, closed)
	if err != nil {
		return nil, err
	}
	expected, _ := summary["cash_expected"].(float64)
	summary["cash_actual"] = closingCash
	summary["cash_diff"] = round2(closingCash - expected)
	_ = opening
	closed["summary"] = summary
	return map[string]any{"ok": true, "shift": closed}, nil
}

// Shifts lists recent shifts, newest first, each with its summary.
func (s *Store) Shifts() ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT id FROM shifts ORDER BY opened_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := []map[string]any{}
	for _, id := range ids {
		sh, err := s.shiftByID(id)
		if err != nil || sh == nil {
			continue
		}
		if summary, err := s.summarizeShiftOpen(id, sh); err == nil {
			if sh["status"] == "closed" {
				closing, _ := sh["closing_cash"].(float64)
				expected, _ := summary["cash_expected"].(float64)
				summary["cash_actual"] = closing
				summary["cash_diff"] = round2(closing - expected)
			}
			sh["summary"] = summary
		}
		out = append(out, sh)
	}
	return out, nil
}

func (s *Store) summarizeShiftOpen(shiftID string, sh map[string]any) (map[string]any, error) {
	orders, err := s.summarizeOrders(`shift_id=?`, shiftID)
	if err != nil {
		return nil, err
	}
	deps, err := s.summarizeDeposits(`shift_id=?`, shiftID)
	if err != nil {
		return nil, err
	}
	setts, err := s.summarizeSettlements(`shift_id=?`, shiftID)
	if err != nil {
		return nil, err
	}
	return mergeSummary(orders, deps, setts, sh), nil
}

// ---------------------------------------------------------------- Summary helpers

func (s *Store) summarizeOrders(where string, args ...any) (map[string]any, error) {
	q := `SELECT o.kind, o.payment_method, o.amount, o.bonus, o.discount, o.payable, o.paid, o.credit, o.refunded_amount,
		COALESCE((SELECT SUM(s.amount) FROM order_settlements s WHERE s.order_id=o.id),0)
		FROM orders o`
	if where != "" {
		q += ` WHERE ` + where
	}
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := map[string]float64{}
	byKind := map[string]float64{}
	kindCount := map[string]int{}
	out := map[string]any{
		"orders_count": 0, "recharge_total": 0.0, "recharge_bonus": 0.0,
		"checkout_total": 0.0, "checkout_gross": 0.0, "discount_total": 0.0,
		"refunds_total": 0.0, "credit_outstanding": 0.0, "paid_total": 0.0,
		"orders_by_kind": byKind, "orders_by_kind_count": kindCount,
	}
	_ = out
	var ordersCount int
	var rechargeTotal, rechargeBonus, checkoutTotal, checkoutGross, discountTotal, refundsTotal, creditOutstanding, paidTotal float64
	for rows.Next() {
		var kind, pm string
		var amount, bonus, discount, payable, paid, credit, refunded, settled float64
		if err := rows.Scan(&kind, &pm, &amount, &bonus, &discount, &payable, &paid, &credit, &refunded, &settled); err != nil {
			return nil, err
		}
		ordersCount++
		kindCount[kind]++
		byKind[kind] += amount
		if pm != "" {
			if _, ok := payments[pm]; !ok {
				payments[pm] = 0
			}
		}
		switch kind {
		case "refund":
			refundsTotal += amount
			if pm != "" {
				payments[pm] -= amount
			}
		default:
			paidTotal += paid
			if pm != "" {
				// Credit settled later is counted when it is collected (order_settlements), not again as the original channel.
				payments[pm] += paid - settled
			}
			discountTotal += discount
			creditOutstanding += credit
			switch kind {
			case "recharge":
				rechargeTotal += amount
				rechargeBonus += bonus
			case "checkout":
				checkoutTotal += payable
				checkoutGross += amount
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for k, v := range payments {
		payments[k] = round2(v)
	}
	return map[string]any{
		"orders_count": ordersCount, "recharge_total": round2(rechargeTotal),
		"recharge_bonus": round2(rechargeBonus), "checkout_total": round2(checkoutTotal),
		"checkout_gross": round2(checkoutGross), "discount_total": round2(discountTotal),
		"refunds_total": round2(refundsTotal), "credit_outstanding": round2(creditOutstanding),
		"paid_total": round2(paidTotal), "payments": payments,
		"orders_by_kind": byKind, "orders_by_kind_count": kindCount,
	}, nil
}

func (s *Store) summarizeDeposits(where string, args ...any) (map[string]any, error) {
	q := `SELECT payment_method, amount, refunded FROM deposits`
	if where != "" {
		q += ` WHERE ` + where
	}
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	collected, refunded := 0.0, 0.0
	byMethod := map[string]float64{}
	refByMethod := map[string]float64{}
	for rows.Next() {
		var pm string
		var amount, ref float64
		if err := rows.Scan(&pm, &amount, &ref); err != nil {
			return nil, err
		}
		collected += amount
		refunded += ref
		byMethod[pm] += amount
		refByMethod[pm] += ref
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for k, v := range byMethod {
		byMethod[k] = round2(v)
	}
	for k, v := range refByMethod {
		refByMethod[k] = round2(v)
	}
	return map[string]any{
		"deposit_collected": round2(collected), "deposit_refunded": round2(refunded),
		"deposit_collected_by_method": byMethod, "deposit_refunded_by_method": refByMethod,
	}, nil
}

func (s *Store) summarizeSettlements(where string, args ...any) (map[string]any, error) {
	q := `SELECT payment_method, amount FROM order_settlements`
	if where != "" {
		q += ` WHERE ` + where
	}
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	total := 0.0
	byMethod := map[string]float64{}
	for rows.Next() {
		var pm string
		var amount float64
		if err := rows.Scan(&pm, &amount); err != nil {
			return nil, err
		}
		total += amount
		byMethod[pm] += amount
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for k, v := range byMethod {
		byMethod[k] = round2(v)
	}
	return map[string]any{"credit_settled": round2(total), "settlements": byMethod}, nil
}

func mergeSummary(orders, deposits, setts, sh map[string]any) map[string]any {
	payments := map[string]float64{}
	for _, m := range []map[string]float64{orders["payments"].(map[string]float64), setts["settlements"].(map[string]float64)} {
		for k, v := range m {
			payments[k] = round2(payments[k] + v)
		}
	}
	depBy := deposits["deposit_collected_by_method"].(map[string]float64)
	depRef := deposits["deposit_refunded_by_method"].(map[string]float64)
	opening := 0.0
	if sh != nil {
		opening, _ = sh["opening_cash"].(float64)
	}
	cashExpected := round2(opening + payments["cash"] + depBy["cash"] - depRef["cash"])
	out := map[string]any{
		"payments": payments, "cash_expected": cashExpected,
		"opening_cash": opening,
	}
	for k, v := range orders {
		if k != "payments" {
			out[k] = v
		}
	}
	for k, v := range deposits {
		out[k] = v
	}
	out["credit_settled"] = setts["credit_settled"]
	out["settlements"] = setts["settlements"]
	return out
}

// ---------------------------------------------------------------- Daily report

// DailyReport aggregates one day's orders, deposits and billing sessions.
func (s *Store) DailyReport(date string) (map[string]any, error) {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	stats, err := s.DailyStats(date)
	if err != nil {
		return nil, err
	}
	orders, err := s.summarizeOrders(`created_at LIKE ?`, date+"%")
	if err != nil {
		return nil, err
	}
	deps, err := s.summarizeDeposits(`created_at LIKE ?`, date+"%")
	if err != nil {
		return nil, err
	}
	setts, err := s.summarizeSettlements(`created_at LIKE ?`, date+"%")
	if err != nil {
		return nil, err
	}
	summary := mergeSummary(orders, deps, setts, map[string]any{"opening_cash": 0.0})
	out := map[string]any{"date": date, "billing": stats, "summary": summary}
	return out, nil
}

// ---------------------------------------------------------------- Member ledger

// MemberLedger lists recent wallet entries for an account, newest first.
func (s *Store) MemberLedger(account string) ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT id, account, kind, amount, balance_after, memo, operator, created_at
		FROM member_ledger WHERE account=? ORDER BY created_at DESC, id DESC LIMIT 200`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, acc, kind, memo, operator, createdAt string
		var amount, balanceAfter float64
		if err := rows.Scan(&id, &acc, &kind, &amount, &balanceAfter, &memo, &operator, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "account": acc, "kind": kind, "amount": amount,
			"balance_after": balanceAfter, "memo": memo, "operator": operator, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}
