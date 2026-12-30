package main

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// TestMySQLSwitchDrill 需要真实 MySQL（设置 NETBAR_MYSQL_DSN，CI 的 mysql 服务或 scripts/mysql-switch-drill.sh 会提供）。
func TestMySQLSwitchDrill(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NETBAR_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("NETBAR_MYSQL_DSN 未设置，跳过 MySQL 切换演练")
	}
	ctx := context.Background()

	dst, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if err := dst.Ping(); err != nil {
		t.Fatalf("目标 MySQL 不可用: %v", err)
	}
	// 目标表结构以 MySQL 为准，模拟各模块以 -dsn 启动后自动建好的表。
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS drill_members (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			balance DOUBLE NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT ''
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS drill_orders (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			member_id VARCHAR(64) NOT NULL,
			amount DOUBLE NOT NULL,
			note VARCHAR(255) NOT NULL DEFAULT ''
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	} {
		if _, err := dst.Exec(ddl); err != nil {
			t.Fatalf("建目标表失败: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = dst.Exec("DROP TABLE IF EXISTS drill_members, drill_orders")
	})

	srcPath := seedDrillSource(t)

	// 1) 首次全量迁移并校验。
	var out bytes.Buffer
	if err := run(ctx, options{From: srcPath, DSN: dsn, Truncate: true, Verify: true, Out: &out}); err != nil {
		t.Fatalf("首次迁移失败: %v\n%s", err, out.String())
	}
	var name string
	if err := dst.QueryRow(`SELECT name FROM drill_members WHERE id = 'm1'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "张三" {
		t.Fatalf("中文字段迁移错误: %q", name)
	}

	// 2) 重复执行 -truncate 结果幂等。
	out.Reset()
	if err := run(ctx, options{From: srcPath, DSN: dsn, Truncate: true, Verify: true, Out: &out}); err != nil {
		t.Fatalf("重复迁移失败: %v\n%s", err, out.String())
	}

	// 3) 演练模式：先生成源库一致快照，再全量重放并校验。
	out.Reset()
	if err := run(ctx, options{From: srcPath, DSN: dsn, Drill: true, Out: &out}); err != nil {
		t.Fatalf("演练模式失败: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "演练快照") {
		t.Fatalf("演练模式未生成快照: %s", out.String())
	}

	// 4) dry-run 不写入：先清空目标表，dry-run 后目标仍为空。
	if _, err := dst.Exec("DELETE FROM drill_members"); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, options{From: srcPath, DSN: dsn, DryRun: true, Out: &out}); err != nil {
		t.Fatalf("dry-run 失败: %v", err)
	}
	if n := countTarget(t, dst, "drill_members"); n != 0 {
		t.Fatalf("dry-run 写入了 %d 行", n)
	}

	// 5) 校验能发现差异。
	if err := run(ctx, options{From: srcPath, DSN: dsn, Truncate: true, Verify: true, Out: &out}); err != nil {
		t.Fatalf("恢复迁移失败: %v", err)
	}
	srcDB, err := sql.Open("sqlite", srcPath)
	if err != nil {
		t.Fatal(err)
	}
	defer srcDB.Close()
	if _, err := dst.Exec(`DELETE FROM drill_members WHERE id = 'm2'`); err != nil {
		t.Fatal(err)
	}
	if err := verifyTable(ctx, srcDB, dst, "drill_members", true); err == nil {
		t.Fatal("目标缺行时校验应失败")
	}

	// 6) 目标缺表时返回错误（CLI 非零退出码）。
	missing := filepath.Join(t.TempDir(), "missing.db")
	md, err := sql.Open("sqlite", missing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(`CREATE TABLE drill_missing (id TEXT PRIMARY KEY, v TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(`INSERT INTO drill_missing (id, v) VALUES ('x1', 'only-source')`); err != nil {
		t.Fatal(err)
	}
	_ = md.Close()
	if err := run(ctx, options{From: missing, DSN: dsn, Out: &out}); err == nil {
		t.Fatal("目标缺表时应返回错误")
	}
}

func countTarget(t *testing.T, dst *sql.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := dst.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedDrillSource 生成源 SQLite 库（含中文、空串与数值），并额外建一张目标库没有的表用于失败用例。
func seedDrillSource(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.db")
	d, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	stmts := []string{
		`CREATE TABLE drill_members (id TEXT PRIMARY KEY, name TEXT NOT NULL, balance REAL NOT NULL, status TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE drill_orders (id TEXT PRIMARY KEY, member_id TEXT NOT NULL, amount REAL NOT NULL, note TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO drill_members (id, name, balance, status) VALUES ('m1', '张三', 100.5, 'active')`,
		`INSERT INTO drill_members (id, name, balance, status) VALUES ('m2', '李四', 0, '')`,
		`INSERT INTO drill_members (id, name, balance, status) VALUES ('m3', 'Alice', 88.25, 'active')`,
		`INSERT INTO drill_orders (id, member_id, amount, note) VALUES ('o1', 'm1', 10, '充值')`,
		`INSERT INTO drill_orders (id, member_id, amount, note) VALUES ('o2', 'm1', 20.5, '')`,
		`INSERT INTO drill_orders (id, member_id, amount, note) VALUES ('o3', 'm2', 5, '退款')`,
		`INSERT INTO drill_orders (id, member_id, amount, note) VALUES ('o4', 'm3', 30, '充值')`,
	}
	for _, s := range stmts {
		if _, err := d.Exec(s); err != nil {
			t.Fatalf("初始化源库失败: %v", err)
		}
	}
	return path
}
