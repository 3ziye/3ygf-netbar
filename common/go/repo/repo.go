// Package repo 提供业务 store 的统一仓储与事务边界：跨 SQLite/MySQL 的
// upsert / insert-ignore / update / delete / count 封装与 WithTx 事务模板，
// 业务 store 不再手写方言分支或重复 Begin/Commit/Rollback。
package repo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// DB 是 common/go/db.Store 与嵌入它的业务 store 均满足的最小接口。
type DB interface {
	DB() *sql.DB
	Driver() string
}

// Conn 同时兼容 *sql.DB 与 *sql.Tx，使同一套 SQL 辅助既能在事务内也能在事务外使用。
type Conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Repo 绑定一个数据库连接与方言。
type Repo struct {
	db     *sql.DB
	driver string
}

// New 基于业务 store 创建仓储。
func New(d DB) *Repo { return &Repo{db: d.DB(), driver: d.Driver()} }

func (r *Repo) DB() *sql.DB    { return r.db }
func (r *Repo) Driver() string { return r.driver }

// WithTx 在事务边界内执行 fn：返回错误或 panic 时回滚，正常返回时提交。
func (r *Repo) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) (err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Upsert 插入或更新一行。
//   - table / cols / conflictCols / updateCols 为标识符（非用户输入）。
//   - conflictCols 是唯一键列（逗号分隔，如 "id" 或 "machine_id,alert_id"）。
//   - cols/vals 是全部插入列与值；updateCols 是冲突时更新的列（可为空，表示 DO NOTHING）。
//   - SQLite 使用 ON CONFLICT ... DO UPDATE/DO NOTHING；MySQL 使用 ON DUPLICATE KEY UPDATE 或 INSERT IGNORE。
func Upsert(ctx context.Context, c Conn, driver, table, conflictCols string, cols []string, vals []any, updateCols []string) error {
	if len(cols) == 0 || len(cols) != len(vals) {
		return fmt.Errorf("repo: cols/vals 不能为空且长度必须一致")
	}
	if conflictCols == "" {
		return fmt.Errorf("repo: conflictCols 必填")
	}
	colSet := map[string]bool{}
	for _, col := range cols {
		colSet[col] = true
	}
	for _, col := range updateCols {
		if !colSet[col] {
			return fmt.Errorf("repo: updateCols 中的 %q 不在 cols 内", col)
		}
	}
	if driver == "mysql" {
		if len(updateCols) == 0 {
			_, err := InsertIgnore(ctx, c, driver, table, conflictCols, cols, vals)
			return err
		}
		parts := make([]string, len(updateCols))
		for i, col := range updateCols {
			parts[i] = col + "=VALUES(" + col + ")"
		}
		query := "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES(" + placeholders(len(cols)) + ")" +
			" ON DUPLICATE KEY UPDATE " + strings.Join(parts, ",")
		_, err := c.ExecContext(ctx, query, vals...)
		return err
	}
	query := "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES(" + placeholders(len(cols)) + ")" +
		" ON CONFLICT(" + conflictCols + ")"
	if len(updateCols) == 0 {
		query += " DO NOTHING"
	} else {
		parts := make([]string, len(updateCols))
		for i, col := range updateCols {
			parts[i] = col + "=excluded." + col
		}
		query += " DO UPDATE SET " + strings.Join(parts, ",")
	}
	_, err := c.ExecContext(ctx, query, vals...)
	return err
}

// InsertIgnore 插入一行；唯一键冲突时忽略。返回是否真正插入了新行（RowsAffected > 0）。
func InsertIgnore(ctx context.Context, c Conn, driver, table, conflictCols string, cols []string, vals []any) (bool, error) {
	if len(cols) == 0 || len(cols) != len(vals) {
		return false, fmt.Errorf("repo: cols/vals 不能为空且长度必须一致")
	}
	var query string
	if driver == "mysql" {
		query = "INSERT IGNORE INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES(" + placeholders(len(cols)) + ")"
	} else {
		if conflictCols == "" {
			return false, fmt.Errorf("repo: sqlite InsertIgnore 需要 conflictCols")
		}
		query = "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES(" + placeholders(len(cols)) + ")" +
			" ON CONFLICT(" + conflictCols + ") DO NOTHING"
	}
	res, err := c.ExecContext(ctx, query, vals...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Insert 插入一行并返回影响行数。
func Insert(ctx context.Context, c Conn, table string, cols []string, vals []any) (int64, error) {
	if len(cols) == 0 || len(cols) != len(vals) {
		return 0, fmt.Errorf("repo: cols/vals 不能为空且长度必须一致")
	}
	query := "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES(" + placeholders(len(cols)) + ")"
	res, err := c.ExecContext(ctx, query, vals...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Update 按 where 条件更新 setCols；args 依次对应 set 列与 where 占位符。
func Update(ctx context.Context, c Conn, table string, setCols []string, where string, args ...any) (int64, error) {
	if len(setCols) == 0 || strings.TrimSpace(where) == "" {
		return 0, fmt.Errorf("repo: setCols 与 where 必填")
	}
	parts := make([]string, len(setCols))
	for i, col := range setCols {
		parts[i] = col + "=?"
	}
	res, err := c.ExecContext(ctx, "UPDATE "+table+" SET "+strings.Join(parts, ",")+" WHERE "+where, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Delete 按 where 条件删除行。
func Delete(ctx context.Context, c Conn, table, where string, args ...any) (int64, error) {
	if strings.TrimSpace(where) == "" {
		return 0, fmt.Errorf("repo: where 必填")
	}
	res, err := c.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+where, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Count 统计满足条件的行数；where 为空表示全表。
func Count(ctx context.Context, c Conn, table, where string, args ...any) (int64, error) {
	query := "SELECT COUNT(*) FROM " + table
	if strings.TrimSpace(where) != "" {
		query += " WHERE " + where
	}
	var n int64
	err := c.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
