// Package store implements shop data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS products (
  id    VARCHAR(64) PRIMARY KEY,
  name  VARCHAR(255) NOT NULL,
  price DOUBLE      NOT NULL,
  stock INTEGER     NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS orders (
  id         VARCHAR(64) PRIMARY KEY,
  product_id VARCHAR(64) NOT NULL,
  machine_id VARCHAR(64) NOT NULL DEFAULT '',
  quantity   INTEGER     NOT NULL,
  total      DOUBLE      NOT NULL,
  status     VARCHAR(16) NOT NULL DEFAULT 'pending',
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_orders_machine ON orders(machine_id);
CREATE TABLE IF NOT EXISTS members (
  id         VARCHAR(64) PRIMARY KEY,
  account    VARCHAR(128) NOT NULL,
  name       VARCHAR(128) NOT NULL DEFAULT '',
  level      VARCHAR(32)  NOT NULL DEFAULT 'normal',
  balance    DOUBLE      NOT NULL DEFAULT 0,
  created_at VARCHAR(40) NOT NULL,
  updated_at VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_members_account ON members(account);
CREATE TABLE IF NOT EXISTS member_transactions (
  id            VARCHAR(64) PRIMARY KEY,
  member_id     VARCHAR(64) NOT NULL,
  account       VARCHAR(128) NOT NULL DEFAULT '',
  kind          VARCHAR(32) NOT NULL,
  amount        DOUBLE NOT NULL,
  balance_after DOUBLE NOT NULL,
  memo          VARCHAR(255) NOT NULL DEFAULT '',
  created_at    VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_member_tx_account ON member_transactions(account);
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
	// Upgrade older databases: add order payment columns and the members table (skipped if already present on first start).
	if err := db.EnsureColumns(d, driver, "orders", map[string]string{
		"account":        "VARCHAR(128) NOT NULL DEFAULT ''",
		"pay_method":     "VARCHAR(32) NOT NULL DEFAULT 'cash'",
		"channel":        "VARCHAR(32) NOT NULL DEFAULT ''",
		"transaction_id": "VARCHAR(64) NOT NULL DEFAULT ''",
		"paid_at":        "VARCHAR(40) NOT NULL DEFAULT ''",
		"delivered_at":   "VARCHAR(40) NOT NULL DEFAULT ''",
	}); err != nil {
		d.Close()
		return nil, err
	}
	// Seed demo products on first start (skipped if any already exist).
	if n := s.countProducts(); n == 0 {
		_ = s.UpsertProduct("drink-cola", "可乐", 5.0, 24)
		_ = s.UpsertProduct("snack-chips", "薯片", 8.0, 12)
	}
	return s, nil
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) countProducts() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&n)
	return n
}

// UpsertProduct adds or updates a product.
func (s *Store) UpsertProduct(id, name string, price float64, stock int) error {
	return db.Upsert(s.db, s.driver, "products", "id", id,
		[]string{"name", "price", "stock"}, []any{name, price, stock})
}

// Products lists all products.
func (s *Store) Products() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, name, price, stock FROM products ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name string
		var price float64
		var stock int
		if err := rows.Scan(&id, &name, &price, &stock); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "price": price, "stock": stock})
	}
	return out, rows.Err()
}

// Order places an order: validate product and stock, decrement stock, then write the order.
// account is the member account (optional; empty means a walk-in); payMethod selects the payment method (cash / wechat / alipay / balance).
func (s *Store) Order(productID, machineID string, quantity int, account, payMethod string) (map[string]any, error) {
	if quantity <= 0 {
		return nil, errors.New("数量必须大于 0")
	}
	var name string
	var price float64
	var stock int
	err := s.db.QueryRow(`SELECT name, price, stock FROM products WHERE id=?`, productID).
		Scan(&name, &price, &stock)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("商品 %s 不存在", productID)
	}
	if err != nil {
		return nil, err
	}
	if stock < quantity {
		return nil, fmt.Errorf("商品 %s 库存不足（剩余 %d）", name, stock)
	}
	if _, err := s.db.Exec(`UPDATE products SET stock=stock-? WHERE id=?`, quantity, productID); err != nil {
		return nil, err
	}
	if payMethod == "" {
		payMethod = "cash"
	}
	now := time.Now()
	order := map[string]any{
		"id":         fmt.Sprintf("O-%d-%s", now.UnixMilli(), productID),
		"product_id": productID,
		"name":       name,
		"machine_id": machineID,
		"quantity":   quantity,
		"total":      round2(price * float64(quantity)),
		"status":     "pending",
		"account":    account,
		"pay_method": payMethod,
		"created_at": now.Format(time.RFC3339),
	}
	_, err = s.db.Exec(`INSERT INTO orders (id, product_id, machine_id, quantity, total, status, created_at, account, pay_method)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		order["id"], productID, machineID, quantity, order["total"], order["status"], order["created_at"], account, payMethod)
	if err != nil {
		return nil, err
	}
	return order, nil
}

// Orders lists orders for a machine, or all orders, up to 100 records.
func (s *Store) Orders(machineID string) ([]map[string]any, error) {
	query := `SELECT id, product_id, machine_id, quantity, total, status, created_at,
		account, pay_method, channel, transaction_id, paid_at, delivered_at FROM orders`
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
		var id, productID, mid, status, createdAt string
		var account, payMethod, channel, transactionID, paidAt, deliveredAt string
		var quantity int
		var total float64
		if err := rows.Scan(&id, &productID, &mid, &quantity, &total, &status, &createdAt,
			&account, &payMethod, &channel, &transactionID, &paidAt, &deliveredAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "product_id": productID, "machine_id": mid, "quantity": quantity,
			"total": round2(total), "status": status, "created_at": createdAt,
			"account": account, "pay_method": payMethod, "channel": channel,
			"transaction_id": transactionID, "paid_at": paidAt, "delivered_at": deliveredAt,
		})
	}
	return out, rows.Err()
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// ---------------------------------------------------------------- Member balance

// UpsertMember adds or updates a member (new card / profile change at the cashier).
func (s *Store) UpsertMember(account, name, level string, balance float64) (map[string]any, error) {
	if account == "" {
		return nil, errors.New("account 必填")
	}
	if level == "" {
		level = "normal"
	}
	now := time.Now().Format(time.RFC3339)
	if err := db.Upsert(s.db, s.driver, "members", "id", account,
		[]string{"account", "name", "level", "balance", "created_at", "updated_at"},
		[]any{account, name, level, balance, now, now}); err != nil {
		return nil, err
	}
	return s.Member(account)
}

// Member looks up a member by account.
func (s *Store) Member(account string) (map[string]any, error) {
	var id, acc, name, level, createdAt, updatedAt string
	var balance float64
	err := s.db.QueryRow(`SELECT id, account, name, level, balance, created_at, updated_at
		FROM members WHERE id=? OR account=? LIMIT 1`, account, account).
		Scan(&id, &acc, &name, &level, &balance, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("会员 %s 不存在", account)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": id, "account": acc, "name": name, "level": level,
		"balance": round2(balance), "created_at": createdAt, "updated_at": updatedAt,
	}, nil
}

// Members lists all members.
func (s *Store) Members() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT id, account, name, level, balance, created_at, updated_at
		FROM members ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, acc, name, level, createdAt, updatedAt string
		var balance float64
		if err := rows.Scan(&id, &acc, &name, &level, &balance, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "account": acc, "name": name, "level": level,
			"balance": round2(balance), "created_at": createdAt, "updated_at": updatedAt,
		})
	}
	return out, rows.Err()
}

// Recharge tops up a member's balance and writes a transaction.
func (s *Store) Recharge(account string, amount float64, memo string) (map[string]any, error) {
	if amount <= 0 {
		return nil, errors.New("充值金额必须大于 0")
	}
	m, err := s.Member(account)
	if err != nil {
		if !strings.Contains(err.Error(), "不存在") {
			return nil, err
		}
		if _, err := s.UpsertMember(account, "", "normal", 0); err != nil {
			return nil, err
		}
		m, err = s.Member(account)
		if err != nil {
			return nil, err
		}
	}
	balance := round2(m["balance"].(float64) + amount)
	if err := s.setBalance(account, balance); err != nil {
		return nil, err
	}
	reference, err := s.writeMemberTx(account, m["id"].(string), "recharge", amount, balance, memo)
	if err != nil {
		return nil, err
	}
	out, err := s.Member(account)
	if err != nil {
		return nil, err
	}
	// The transaction ID is the idempotency key used by billingd to extend active sessions exactly once.
	out["reference"] = reference
	return out, nil
}

// Consume charges a member, rejecting the request if the balance is insufficient.
func (s *Store) Consume(account string, amount float64, memo string) (map[string]any, error) {
	if amount < 0 {
		return nil, errors.New("扣款金额不能为负")
	}
	m, err := s.Member(account)
	if err != nil {
		return nil, err
	}
	balance := m["balance"].(float64)
	if round2(balance) < round2(amount) {
		return nil, fmt.Errorf("会员 %s 余额不足（余额 %.2f，需 %.2f）", account, balance, amount)
	}
	after := round2(balance - amount)
	if err := s.setBalance(account, after); err != nil {
		return nil, err
	}
	if _, err := s.writeMemberTx(account, m["id"].(string), "consume", -amount, after, memo); err != nil {
		return nil, err
	}
	return s.Member(account)
}

// setBalance updates a member's balance and last-updated time.
func (s *Store) setBalance(account string, balance float64) error {
	_, err := s.db.Exec(`UPDATE members SET balance=?, updated_at=? WHERE id=? OR account=?`,
		balance, time.Now().Format(time.RFC3339), account, account)
	return err
}

// writeMemberTx writes a member balance transaction.
func (s *Store) writeMemberTx(account, memberID, kind string, amount, balanceAfter float64, memo string) (string, error) {
	now := time.Now()
	id := fmt.Sprintf("MT-%d-%s-%s", now.UnixMilli(), account, kind)
	_, err := s.db.Exec(`INSERT INTO member_transactions
		(id, member_id, account, kind, amount, balance_after, memo, created_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		id, memberID, account, kind, amount, balanceAfter, memo, now.Format(time.RFC3339))
	return id, err
}

// MemberTransactions lists a member's balance transactions, up to 100 records.
func (s *Store) MemberTransactions(account string) ([]map[string]any, error) {
	query := `SELECT id, member_id, account, kind, amount, balance_after, memo, created_at FROM member_transactions`
	args := []any{}
	if account != "" {
		query += ` WHERE account=?`
		args = append(args, account)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT 100`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, memberID, acc, kind, memo, createdAt string
		var amount, balanceAfter float64
		if err := rows.Scan(&id, &memberID, &acc, &kind, &amount, &balanceAfter, &memo, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "member_id": memberID, "account": acc, "kind": kind,
			"amount": amount, "balance_after": balanceAfter, "memo": memo, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// ------------------------------------------------------------ Order payment flow

// PayOrder handles a payment callback: idempotent (an already-paid order returns its current status), and supports balance payment.
// channel: wechat / alipay / balance / cash; transactionID is the third-party transaction id.
func (s *Store) PayOrder(orderID, channel, transactionID, account string) (map[string]any, error) {
	order, err := s.loadOrder(orderID)
	if err != nil {
		return nil, err
	}
	if order["status"] == "paid" || order["status"] == "delivered" {
		return order, nil // idempotent: duplicate callbacks never charge twice
	}
	// Balance payment: charge the member account (rejected if the balance is insufficient).
	if channel == "balance" {
		if account == "" {
			account = order["account"].(string)
		}
		if account == "" {
			return nil, errors.New("余额支付需指定会员账号")
		}
		if _, err := s.Consume(account, order["total"].(float64), "订单 "+orderID); err != nil {
			return nil, err
		}
	}
	now := time.Now().Format(time.RFC3339)
	if _, err := s.db.Exec(`UPDATE orders SET status='paid', channel=?, transaction_id=?, paid_at=?,
		account=CASE WHEN ?<>'' THEN ? ELSE account END WHERE id=?`,
		channel, transactionID, now, account, account, orderID); err != nil {
		return nil, err
	}
	return s.loadOrder(orderID)
}

// DeliverOrder marks an order as delivered.
func (s *Store) DeliverOrder(orderID string) (map[string]any, error) {
	order, err := s.loadOrder(orderID)
	if err != nil {
		return nil, err
	}
	if order["status"] == "pending" {
		return nil, fmt.Errorf("订单 %s 尚未支付，不能出货", orderID)
	}
	now := time.Now().Format(time.RFC3339)
	if _, err := s.db.Exec(`UPDATE orders SET status='delivered', delivered_at=? WHERE id=?`, now, orderID); err != nil {
		return nil, err
	}
	return s.loadOrder(orderID)
}

// loadOrder reads a single order.
func (s *Store) loadOrder(orderID string) (map[string]any, error) {
	var id, productID, mid, status, createdAt string
	var quantity int
	var total float64
	var account, payMethod, channel, transactionID, paidAt, deliveredAt string
	err := s.db.QueryRow(`SELECT id, product_id, machine_id, quantity, total, status, created_at,
		account, pay_method, channel, transaction_id, paid_at, delivered_at
		FROM orders WHERE id=?`, orderID).
		Scan(&id, &productID, &mid, &quantity, &total, &status, &createdAt,
			&account, &payMethod, &channel, &transactionID, &paidAt, &deliveredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("订单 %s 不存在", orderID)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": id, "product_id": productID, "machine_id": mid, "quantity": quantity,
		"total": round2(total), "status": status, "created_at": createdAt,
		"account": account, "pay_method": payMethod, "channel": channel,
		"transaction_id": transactionID, "paid_at": paidAt, "delivered_at": deliveredAt,
	}, nil
}

// DailyStats aggregates the shop data for one day (date is YYYY-MM-DD, matched by RFC3339 prefix).
// Returns shop_revenue (paid order amount), new_members (newly registered members), and active_members (members with transactions that day).
func (s *Store) DailyStats(date string) (map[string]any, error) {
	out := map[string]any{"date": date, "shop_revenue": 0.0, "new_members": 0, "active_members": 0}
	var revenue float64
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(total),0) FROM orders WHERE status IN ('paid','delivered') AND COALESCE(paid_at, created_at) LIKE ?`, date+"%").Scan(&revenue); err != nil {
		return nil, err
	}
	var newMembers int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM members WHERE created_at LIKE ?`, date+"%").Scan(&newMembers); err != nil {
		return nil, err
	}
	var activeMembers int
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT account) FROM member_transactions WHERE created_at LIKE ? AND account != ''`, date+"%").Scan(&activeMembers); err != nil {
		return nil, err
	}
	out["shop_revenue"] = revenue
	out["new_members"] = newMembers
	out["active_members"] = activeMembers
	return out, nil
}
