package downloader

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

const schemaSQLite = `
CREATE TABLE IF NOT EXISTS applied_patches (
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL DEFAULT '',
  hash TEXT NOT NULL,
  zip_id TEXT NOT NULL DEFAULT '',
  applied_at TEXT NOT NULL,
  extract_to TEXT NOT NULL DEFAULT ''
);
`
const schemaMySQL = `
CREATE TABLE IF NOT EXISTS applied_patches (
  id VARCHAR(128) NOT NULL PRIMARY KEY,
  code VARCHAR(64) NOT NULL DEFAULT '',
  hash VARCHAR(64) NOT NULL,
  zip_id VARCHAR(160) NOT NULL DEFAULT '',
  applied_at VARCHAR(40) NOT NULL,
  extract_to VARCHAR(512) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
`

// PatchStore records applied patches.
type PatchStore struct {
	db     *sql.DB
	driver string
}

// OpenStore opens the patch state DB: MySQL when dsn is non-empty, otherwise SQLite.
func OpenStore(sqlitePath, dsn string) (*PatchStore, error) {
	var db *sql.DB
	var err error
	driver := "sqlite"
	if dsn != "" {
		db, err = sql.Open("mysql", dsn)
		driver = "mysql"
	} else {
		if dir := filepath.Dir(sqlitePath); dir != "." {
			_ = os.MkdirAll(dir, 0o755)
		}
		db, err = sql.Open("sqlite", sqlitePath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	}
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	schema := schemaSQLite
	if driver == "mysql" {
		schema = schemaMySQL
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumns(db, driver); err != nil {
		db.Close()
		return nil, err
	}
	return &PatchStore{db: db, driver: driver}, nil
}

// ensureColumns adds newer columns to an existing DB.
func ensureColumns(db *sql.DB, driver string) error {
	stmt := "ALTER TABLE applied_patches ADD COLUMN code TEXT NOT NULL DEFAULT ''"
	if driver == "mysql" {
		stmt = "ALTER TABLE applied_patches ADD COLUMN code VARCHAR(64) NOT NULL DEFAULT ''"
	}
	_, _ = db.Exec(stmt) // ignore if it already exists
	return nil
}

func (s *PatchStore) Close() error { return s.db.Close() }

// Applied reads all applied patches (newest first).
func (s *PatchStore) Applied() ([]AppliedPatch, error) {
	rows, err := s.db.Query(`SELECT id,code,hash,zip_id,applied_at,extract_to FROM applied_patches ORDER BY applied_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppliedPatch{}
	for rows.Next() {
		var a AppliedPatch
		if err := rows.Scan(&a.ID, &a.Code, &a.Hash, &a.ZipID, &a.AppliedAt, &a.ExtractTo); err == nil {
			out = append(out, a)
		}
	}
	err = rows.Err()
	sort.Slice(out, func(i, j int) bool { return out[i].AppliedAt > out[j].AppliedAt })
	return out, err
}

// IsApplied reports whether a patch was applied with the given hash (a hash change means reapply).
func (s *PatchStore) IsApplied(id, hash string) bool {
	var got string
	err := s.db.QueryRow(`SELECT hash FROM applied_patches WHERE id=?`, id).Scan(&got)
	return err == nil && got == hash
}

// MarkApplied records that a patch was applied.
func (s *PatchStore) MarkApplied(a AppliedPatch) error {
	if a.AppliedAt == "" {
		a.AppliedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO applied_patches(id,code,hash,zip_id,applied_at,extract_to) VALUES(?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET code=excluded.code, hash=excluded.hash, zip_id=excluded.zip_id, applied_at=excluded.applied_at, extract_to=excluded.extract_to`,
			a.ID, a.Code, a.Hash, a.ZipID, a.AppliedAt, a.ExtractTo)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO applied_patches(id,code,hash,zip_id,applied_at,extract_to) VALUES(?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE code=VALUES(code), hash=VALUES(hash), zip_id=VALUES(zip_id), applied_at=VALUES(applied_at), extract_to=VALUES(extract_to)`,
		a.ID, a.Code, a.Hash, a.ZipID, a.AppliedAt, a.ExtractTo)
	return err
}

// jsonString is used for status output (kept for diagnostics).
func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
