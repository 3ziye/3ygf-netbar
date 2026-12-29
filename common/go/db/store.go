package db

import (
	"database/sql"
	"fmt"
)

// Store 是各模块 store 的公共底座：统一 SQLite/MySQL 双驱动打开、建表与补列。
// 各业务 store 可持有 *Store 并按需暴露自己的查询方法。
type Store struct {
	db     *sql.DB
	driver string
}

// OpenStore 打开数据库并初始化 schema；ensure 按表名给出升级需要补齐的列。
func OpenStore(sqlitePath, mysqlDSN, schema string, ensure map[string]map[string]string) (*Store, error) {
	d, driver, err := Open(sqlitePath, mysqlDSN)
	if err != nil {
		return nil, err
	}
	if schema != "" {
		if _, err := d.Exec(schema); err != nil {
			d.Close()
			return nil, fmt.Errorf("初始化表结构失败: %w", err)
		}
	}
	for table, cols := range ensure {
		if err := EnsureColumns(d, driver, table, cols); err != nil {
			d.Close()
			return nil, err
		}
	}
	return &Store{db: d, driver: driver}, nil
}

func (s *Store) DB() *sql.DB   { return s.db }
func (s *Store) Driver() string { return s.driver }
func (s *Store) Mode() string   { return s.driver }
func (s *Store) Close() error   { return s.db.Close() }
