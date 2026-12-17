// dbmigrate migrates data from SQLite to MySQL (a one-off tool for the production switch).
//
// Usage:
//   go run ./cmd/dbmigrate -from data/shopd.db -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_shop?charset=utf8mb4&parseTime=true"
//   go run ./cmd/dbmigrate -from data/shopd.db -dsn "..." -tables members,member_transactions -dry-run
//
// Behavior:
//   - Reads each source table's schema and data, inserting table by table using the target's existing schema (column-name intersection; missing columns skipped).
//   - Does not overwrite existing target data by default; add -truncate to empty the target tables first.
//   - Back up the MySQL target before migrating.
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

func main() {
	from := flag.String("from", "", "源 SQLite 数据库路径（必填）")
	dsn := flag.String("dsn", "", "目标 MySQL DSN（必填）")
	tables := flag.String("tables", "", "只迁移指定表（逗号分隔），默认全部")
	truncate := flag.Bool("truncate", false, "迁移前清空目标表")
	dryRun := flag.Bool("dry-run", false, "只统计不写入")
	flag.Parse()

	if *from == "" || *dsn == "" {
		flag.Usage()
		os.Exit(1)
	}

	src, err := sql.Open("sqlite", *from+"?_pragma=busy_timeout(5000)")
	if err != nil {
		log.Fatalf("打开源库失败: %v", err)
	}
	defer src.Close()
	if err := src.Ping(); err != nil {
		log.Fatalf("源库不可用: %v", err)
	}

	dst, err := sql.Open("mysql", *dsn)
	if err != nil {
		log.Fatalf("打开目标库失败: %v", err)
	}
	defer dst.Close()
	if err := dst.Ping(); err != nil {
		log.Fatalf("目标库不可用: %v", err)
	}

	all, err := srcTables(src)
	if err != nil {
		log.Fatalf("读取源库表清单失败: %v", err)
	}
	want := map[string]bool{}
	for _, t := range strings.Split(*tables, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			want[t] = true
		}
	}

	totalRows := 0
	for _, table := range all {
		if len(want) > 0 && !want[table] {
			continue
		}
		n, err := migrateTable(src, dst, table, *truncate, *dryRun)
		if err != nil {
			log.Printf("迁移表 %s 失败: %v", table, err)
			continue
		}
		totalRows += n
		log.Printf("表 %-22s 迁移 %d 行", table, n)
	}
	log.Printf("迁移完成，共 %d 行", totalRows)
}

// srcTables lists all user tables in the source DB.
func srcTables(src *sql.DB) ([]string, error) {
	rows, err := src.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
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

// migrateTable migrates one table: intersect source and target columns, then insert row by row.
func migrateTable(src, dst *sql.DB, table string, truncate, dryRun bool) (int, error) {
	srcColsMap, err := columnsOf(src, "sqlite", table)
	if err != nil {
		return 0, err
	}
	if len(srcColsMap) == 0 {
		return 0, fmt.Errorf("源表不存在或无列")
	}
	srcCols := sortedKeys(srcColsMap)
	dstCols, err := columnsOf(dst, "mysql", table)
	if err != nil {
		return 0, err
	}
	if len(dstCols) == 0 {
		return 0, fmt.Errorf("目标表不存在（请先在目标库建表）")
	}
	// Intersect columns, keeping the source table's order.
	shared := make([]string, 0, len(srcCols))
	for _, c := range srcCols {
		if dstCols[c] {
			shared = append(shared, c)
		}
	}
	if len(shared) == 0 {
		return 0, fmt.Errorf("源表与目标表无同名列")
	}

	if truncate && !dryRun {
		if _, err := dst.Exec("DELETE FROM " + table); err != nil {
			return 0, fmt.Errorf("清空目标表失败: %w", err)
		}
	}

	query := "SELECT " + strings.Join(shared, ",") + " FROM " + table
	rows, err := src.Query(query)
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
		if _, err := dst.Exec(insert, vals...); err != nil {
			return count, fmt.Errorf("插入失败: %w", err)
		}
		count++
	}
	return count, rows.Err()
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
