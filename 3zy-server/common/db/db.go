// Package db provides unified dual-driver database opening logic.
// It defaults to SQLite for now (modernc.org/sqlite, pure Go, no CGO),
// and switches seamlessly to MySQL once a DSN is configured; both use the database/sql standard interface.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// Open opens a database.
//   - If mysqlDSN is non-empty: connect to MySQL (production mode).
//   - Otherwise open SQLite at sqlitePath (defaults to ./data.db when empty).
// Returns the driver name ("mysql" / "sqlite") for logging and dialect selection.
func Open(sqlitePath, mysqlDSN string) (*sql.DB, string, error) {
	if strings.TrimSpace(mysqlDSN) != "" {
		d, err := sql.Open("mysql", mysqlDSN)
		if err != nil {
			return nil, "", err
		}
		if err := d.Ping(); err != nil {
			d.Close()
			return nil, "", fmt.Errorf("mysql 连接失败: %w", err)
		}
		d.SetMaxOpenConns(8)
		return d, "mysql", nil
	}
	if strings.TrimSpace(sqlitePath) == "" {
		sqlitePath = "data.db"
	}
	if dir := filepath.Dir(sqlitePath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, "", err
		}
	}
	d, err := sql.Open("sqlite", sqlitePath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, "", err
	}
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, "", fmt.Errorf("sqlite 打开失败: %w", err)
	}
	// SQLite has a single writer: limit to 1 connection to avoid concurrent write-lock conflicts (WAL + busy_timeout already help).
	d.SetMaxOpenConns(1)
	return d, "sqlite", nil
}

// Upsert is a cross-dialect "insert or update": ON CONFLICT DO UPDATE for sqlite,
// ON DUPLICATE KEY UPDATE for mysql. cols/vals are all columns except the primary key.
func Upsert(d *sql.DB, driver, table, keyCol string, keyVal any, cols []string, vals []any) error {
	if len(cols) != len(vals) {
		return fmt.Errorf("cols/vals 长度不一致")
	}
	allCols := append([]string{keyCol}, cols...)
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(allCols)), ",")
	sqlStr := "INSERT INTO " + table + " (" + strings.Join(allCols, ",") + ") VALUES(" + placeholders + ")"
	if driver == "sqlite" {
		sqlStr += " ON CONFLICT(" + keyCol + ") DO UPDATE SET " + updateSet("sqlite", cols)
	} else {
		sqlStr += " ON DUPLICATE KEY UPDATE " + updateSet("mysql", cols)
	}
	args := append([]any{keyVal}, vals...)
	_, err := d.Exec(sqlStr, args...)
	return err
}

func updateSet(driver string, cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		if driver == "sqlite" {
			parts[i] = c + "=excluded." + c
		} else {
			parts[i] = c + "=VALUES(" + c + ")"
		}
	}
	return strings.Join(parts, ",")
}

// EnsureColumns makes sure the specified columns exist (used to add fields to old DBs on upgrades).
// cols maps column name -> definition (e.g. "pay_channel VARCHAR(32) NOT NULL DEFAULT ''").
// Existing columns are skipped; both SQLite and MySQL support ALTER TABLE ADD COLUMN.
func EnsureColumns(d *sql.DB, driver, table string, cols map[string]string) error {
	if len(cols) == 0 {
		return nil
	}
	existing, err := tableColumns(d, driver, table)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cols))
	for name := range cols {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if existing[name] {
			continue
		}
		stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, name, cols[name])
		if _, err := d.Exec(stmt); err != nil {
			return fmt.Errorf("补列 %s.%s 失败: %w", table, name, err)
		}
	}
	return nil
}

// tableColumns returns the set of columns already present in a table.
func tableColumns(d *sql.DB, driver, table string) (map[string]bool, error) {
	out := map[string]bool{}
	if driver == "sqlite" {
		rows, err := d.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var cid int
			var name, ctype string
			var notnull int
			var dflt any
			var pk int
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				return nil, err
			}
			out[name] = true
		}
		return out, rows.Err()
	}
	rows, err := d.Query("SHOW COLUMNS FROM " + table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var field, ctype string
		var null, key, extra any
		var deflt any
		if err := rows.Scan(&field, &ctype, &null, &key, &deflt, &extra); err != nil {
			return nil, err
		}
		out[field] = true
	}
	return out, rows.Err()
}
