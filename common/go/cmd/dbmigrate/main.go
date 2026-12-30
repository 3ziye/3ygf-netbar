// dbmigrate migrates data from SQLite to MySQL (a one-off tool for the production switch).
//
// Usage:
//
//	go run ./cmd/dbmigrate -from data/shopd.db -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_shop?charset=utf8mb4&parseTime=true"
//	go run ./cmd/dbmigrate -from data/shopd.db -dsn "..." -tables members,member_transactions -dry-run
//	go run ./cmd/dbmigrate -from data/shopd.db -dsn "..." -truncate -verify
//	go run ./cmd/dbmigrate -from data/shopd.db -dsn "..." -drill
//
// Behavior:
//   - Reads each source table's schema and data, inserting table by table using the target's existing schema (column-name intersection; missing columns skipped).
//   - Does not overwrite existing target data by default; add -truncate to empty the target tables first.
//   - -verify compares per-table row counts and per-column distinct counts with the source after migrating.
//   - -drill snapshots the source database first (VACUUM INTO) to protect the live DB, then runs a full -truncate -verify replay.
//   - Back up the MySQL target before migrating.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"

	"netbar-common/db"
)

type options struct {
	From     string // 源 SQLite 数据库路径
	DSN      string // 目标 MySQL DSN
	Tables   string // 只迁移指定表（逗号分隔），默认全部
	Truncate bool   // 迁移前清空目标表
	DryRun   bool   // 只统计不写入
	Verify   bool   // 迁移后核对行数与各列去重计数
	Drill    bool   // 演练：先对源库做快照，再以 -truncate -verify 全量重放
	Out      io.Writer
}

func (o options) logf(format string, args ...any) {
	if o.Out != nil {
		fmt.Fprintf(o.Out, format+"\n", args...)
	}
}

func main() {
	o := options{}
	from := flag.String("from", "", "源 SQLite 数据库路径（必填）")
	dsn := flag.String("dsn", "", "目标 MySQL DSN（必填）")
	tables := flag.String("tables", "", "只迁移指定表（逗号分隔），默认全部")
	truncate := flag.Bool("truncate", false, "迁移前清空目标表")
	dryRun := flag.Bool("dry-run", false, "只统计不写入")
	verify := flag.Bool("verify", false, "迁移后核对行数与各列去重计数")
	drill := flag.Bool("drill", false, "演练：对源库先做一致快照，再以 -truncate -verify 全量重放")
	flag.Parse()

	if *from == "" || *dsn == "" {
		flag.Usage()
		os.Exit(1)
	}
	o.From, o.DSN, o.Tables = *from, *dsn, *tables
	o.Truncate, o.DryRun, o.Verify, o.Drill = *truncate, *dryRun, *verify, *drill
	o.Out = os.Stderr
	if err := run(context.Background(), o); err != nil {
		log.Printf("迁移失败: %v", err)
		os.Exit(1)
	}
}

// run 执行迁移；任何表失败或校验不通过都返回错误（CLI 以非零退出码结束）。
func run(ctx context.Context, o options) error {
	if o.From == "" || o.DSN == "" {
		return fmt.Errorf("-from 与 -dsn 必填")
	}
	if o.Drill {
		o.Truncate = true
		o.Verify = true
	}
	if o.DryRun {
		o.Verify = false
	}

	srcPath := o.From
	if o.Drill {
		snap, cleanup, err := snapshotSource(ctx, o.From)
		if err != nil {
			return err
		}
		defer cleanup()
		srcPath = snap
		o.logf("演练快照: %s", snap)
	}

	src, _, err := db.Open(srcPath, "")
	if err != nil {
		return fmt.Errorf("源库不可用: %w", err)
	}
	defer src.Close()

	dst, err := sql.Open("mysql", o.DSN)
	if err != nil {
		return fmt.Errorf("打开目标库失败: %w", err)
	}
	defer dst.Close()
	if err := dst.PingContext(ctx); err != nil {
		return fmt.Errorf("目标库不可用: %w", err)
	}

	all, err := srcTables(ctx, src)
	if err != nil {
		return fmt.Errorf("读取源库表清单失败: %w", err)
	}
	want := map[string]bool{}
	for _, t := range strings.Split(o.Tables, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			want[t] = true
		}
	}

	totalRows := 0
	migrated := []string{}
	failures := []string{}
	for _, table := range all {
		if len(want) > 0 && !want[table] {
			continue
		}
		n, err := migrateTable(ctx, src, dst, table, o.Truncate, o.DryRun)
		if err != nil {
			o.logf("迁移表 %s 失败: %v", table, err)
			failures = append(failures, table)
			continue
		}
		totalRows += n
		migrated = append(migrated, table)
		o.logf("表 %-22s 迁移 %d 行", table, n)
	}

	if o.Verify {
		for _, table := range migrated {
			if err := verifyTable(ctx, src, dst, table, o.Truncate); err != nil {
				o.logf("校验表 %s 失败: %v", table, err)
				failures = append(failures, table)
				continue
			}
			o.logf("校验表 %-22s 通过", table)
		}
	}

	o.logf("迁移完成，共 %d 行，%d 张表通过", totalRows, len(migrated))
	if len(failures) > 0 {
		return fmt.Errorf("%d 张表失败: %s", len(failures), strings.Join(failures, ","))
	}
	return nil
}

// snapshotSource 为演练生成源库的一致快照（源库可能正被服务写入），返回快照路径与清理函数。
func snapshotSource(ctx context.Context, path string) (string, func(), error) {
	if _, err := os.Stat(path); err != nil {
		return "", nil, fmt.Errorf("源库不存在: %w", err)
	}
	live, _, err := db.Open(path, "")
	if err != nil {
		return "", nil, fmt.Errorf("源库不可用: %w", err)
	}
	defer live.Close()
	dir, err := os.MkdirTemp("", "netbar-drill-")
	if err != nil {
		return "", nil, err
	}
	snap := filepath.Join(dir, "source.db")
	if err := db.BackupSQLiteTo(ctx, live, snap); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	return snap, func() { _ = os.RemoveAll(dir) }, nil
}

// srcTables lists all user tables in the source DB.
func srcTables(ctx context.Context, src *sql.DB) ([]string, error) {
	rows, err := src.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// sharedColumns returns the column intersection (source order) and the target column set.
func sharedColumns(src, dst *sql.DB, table string) ([]string, map[string]bool, error) {
	srcColsMap, err := columnsOf(src, "sqlite", table)
	if err != nil {
		return nil, nil, err
	}
	if len(srcColsMap) == 0 {
		return nil, nil, fmt.Errorf("源表不存在或无列")
	}
	dstCols, err := columnsOf(dst, "mysql", table)
	if err != nil {
		return nil, nil, err
	}
	if len(dstCols) == 0 {
		return nil, nil, fmt.Errorf("目标表不存在（请先在目标库建表）")
	}
	shared := make([]string, 0, len(srcColsMap))
	for _, c := range sortedKeys(srcColsMap) {
		if dstCols[c] {
			shared = append(shared, c)
		}
	}
	if len(shared) == 0 {
		return nil, nil, fmt.Errorf("源表与目标表无同名列")
	}
	return shared, dstCols, nil
}

// migrateTable migrates one table: intersect source and target columns, then insert row by row.
func migrateTable(ctx context.Context, src, dst *sql.DB, table string, truncate, dryRun bool) (int, error) {
	shared, _, err := sharedColumns(src, dst, table)
	if err != nil {
		return 0, err
	}

	if truncate && !dryRun {
		if _, err := dst.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return 0, fmt.Errorf("清空目标表失败: %w", err)
		}
	}

	query := "SELECT " + strings.Join(shared, ",") + " FROM " + table
	rows, err := src.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(shared)), ",")
	insert := "INSERT INTO " + table + " (" + strings.Join(shared, ",") + ") VALUES(" + placeholders + ")"

	count := 0
	for rows.Next() {
		vals := make([]any, len(shared))
		ptrs := make([]any, len(shared))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return count, err
		}
		if dryRun {
			count++
			continue
		}
		if _, err := dst.ExecContext(ctx, insert, vals...); err != nil {
			return count, fmt.Errorf("插入失败: %w", err)
		}
		count++
	}
	return count, rows.Err()
}

// verifyTable 对比源/目标库的行数与各同名列的去重计数。
// truncate 模式下要求完全一致；非 truncate 模式（追加迁移）只要求目标行数不少于源库。
func verifyTable(ctx context.Context, src, dst *sql.DB, table string, truncate bool) error {
	shared, _, err := sharedColumns(src, dst, table)
	if err != nil {
		return err
	}
	srcCount, err := countRows(ctx, src, table)
	if err != nil {
		return fmt.Errorf("统计源表失败: %w", err)
	}
	dstCount, err := countRows(ctx, dst, table)
	if err != nil {
		return fmt.Errorf("统计目标表失败: %w", err)
	}
	if truncate {
		if srcCount != dstCount {
			return fmt.Errorf("行数不一致: 源=%d 目标=%d", srcCount, dstCount)
		}
		for _, col := range shared {
			sd, err := distinctCount(ctx, src, table, col)
			if err != nil {
				return fmt.Errorf("源表列 %s 去重计数失败: %w", col, err)
			}
			dd, err := distinctCount(ctx, dst, table, col)
			if err != nil {
				return fmt.Errorf("目标表列 %s 去重计数失败: %w", col, err)
			}
			if sd != dd {
				return fmt.Errorf("列 %s 去重计数不一致: 源=%d 目标=%d", col, sd, dd)
			}
		}
		return nil
	}
	if dstCount < srcCount {
		return fmt.Errorf("目标行数少于源表: 源=%d 目标=%d", srcCount, dstCount)
	}
	return nil
}

func countRows(ctx context.Context, d *sql.DB, table string) (int64, error) {
	var n int64
	err := d.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n)
	return n, err
}

func distinctCount(ctx context.Context, d *sql.DB, table, col string) (int64, error) {
	var n int64
	err := d.QueryRowContext(ctx, "SELECT COUNT(DISTINCT "+col+") FROM "+table).Scan(&n)
	return n, err
}

// sortedKeys returns a sorted slice of column names (for a stable migration order).
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// columnsOf returns a table's column-name set (sqlite via PRAGMA, mysql via SHOW COLUMNS).
func columnsOf(d *sql.DB, driver, table string) (map[string]bool, error) {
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
		var null, key, extra, deflt any
		if err := rows.Scan(&field, &ctype, &null, &key, &deflt, &extra); err != nil {
			return nil, err
		}
		out[field] = true
	}
	return out, rows.Err()
}
