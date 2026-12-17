package layer

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

const schemaSQLite = `
CREATE TABLE IF NOT EXISTS sync_progress (
  game_id TEXT PRIMARY KEY,
  server_id TEXT NOT NULL DEFAULT '',
  game_code TEXT NOT NULL DEFAULT '',
  game_name TEXT NOT NULL DEFAULT '',
  version TEXT NOT NULL DEFAULT '',
  hash TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending',
  bytes_done INTEGER NOT NULL DEFAULT 0,
  bytes_total INTEGER NOT NULL DEFAULT 0,
  percent REAL NOT NULL DEFAULT 0,
  source TEXT NOT NULL DEFAULT '',
  chunk_done INTEGER NOT NULL DEFAULT 0,
  chunk_total INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT '',
  install_dir TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS game_chunks (
  game_id TEXT NOT NULL,
  idx INTEGER NOT NULL,
  done INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (game_id, idx)
);
CREATE TABLE IF NOT EXISTS installed_games (
  game_id TEXT PRIMARY KEY,
  hash TEXT NOT NULL DEFAULT '',
  install_dir TEXT NOT NULL DEFAULT '',
  installed_at TEXT NOT NULL DEFAULT ''
);
`
const schemaMySQL = `
CREATE TABLE IF NOT EXISTS sync_progress (
  game_id VARCHAR(160) NOT NULL PRIMARY KEY,
  server_id VARCHAR(128) NOT NULL DEFAULT '',
  game_code VARCHAR(64) NOT NULL DEFAULT '',
  game_name VARCHAR(255) NOT NULL DEFAULT '',
  version VARCHAR(64) NOT NULL DEFAULT '',
  hash VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'pending',
  bytes_done BIGINT NOT NULL DEFAULT 0,
  bytes_total BIGINT NOT NULL DEFAULT 0,
  percent DOUBLE NOT NULL DEFAULT 0,
  source VARCHAR(32) NOT NULL DEFAULT '',
  chunk_done INT NOT NULL DEFAULT 0,
  chunk_total INT NOT NULL DEFAULT 0,
  error VARCHAR(1024) NOT NULL DEFAULT '',
  updated_at VARCHAR(40) NOT NULL DEFAULT '',
  install_dir VARCHAR(1024) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS game_chunks (
  game_id VARCHAR(160) NOT NULL,
  idx INT NOT NULL,
  done INT NOT NULL DEFAULT 0,
  PRIMARY KEY (game_id, idx)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS installed_games (
  game_id VARCHAR(160) NOT NULL PRIMARY KEY,
  hash VARCHAR(64) NOT NULL DEFAULT '',
  install_dir VARCHAR(1024) NOT NULL DEFAULT '',
  installed_at VARCHAR(40) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
`

// Store persists layer3 progress and chunk resume state.
type Store struct {
	db     *sql.DB
	driver string
}

// OpenStore opens the state DB: MySQL when dsn is non-empty, otherwise SQLite.
func OpenStore(sqlitePath, dsn string) (*Store, error) {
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
	return &Store{db: db, driver: driver}, nil
}

// ensureColumns adds newly introduced columns to old DBs.
func ensureColumns(db *sql.DB, driver string) error {
	stmt := "ALTER TABLE sync_progress ADD COLUMN game_code TEXT NOT NULL DEFAULT ''"
	if driver == "mysql" {
		stmt = "ALTER TABLE sync_progress ADD COLUMN game_code VARCHAR(64) NOT NULL DEFAULT ''"
	}
	_, _ = db.Exec(stmt) // ignore if it already exists
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

// ProgressAll returns all game update progress (ordered by update time, descending).
func (s *Store) ProgressAll() ([]Progress, error) {
	rows, err := s.db.Query(`SELECT game_id,server_id,game_code,game_name,version,hash,status,bytes_done,bytes_total,percent,source,chunk_done,chunk_total,error,updated_at,install_dir FROM sync_progress ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Progress{}
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.GameID, &p.ServerID, &p.GameCode, &p.GameName, &p.Version, &p.Hash, &p.Status,
			&p.BytesDone, &p.BytesTotal, &p.Percent, &p.Source, &p.ChunkDone, &p.ChunkTotal,
			&p.Error, &p.UpdatedAt, &p.InstallDir); err == nil {
			out = append(out, p)
		}
	}
	err = rows.Err()
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, err
}

// GetProgress reads a single game's progress.
func (s *Store) GetProgress(gameID string) (*Progress, error) {
	var p Progress
	err := s.db.QueryRow(`SELECT game_id,server_id,game_code,game_name,version,hash,status,bytes_done,bytes_total,percent,source,chunk_done,chunk_total,error,updated_at,install_dir FROM sync_progress WHERE game_id=?`, gameID).
		Scan(&p.GameID, &p.ServerID, &p.GameCode, &p.GameName, &p.Version, &p.Hash, &p.Status,
			&p.BytesDone, &p.BytesTotal, &p.Percent, &p.Source, &p.ChunkDone, &p.ChunkTotal,
			&p.Error, &p.UpdatedAt, &p.InstallDir)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SaveProgress writes/overwrites a game's progress.
func (s *Store) SaveProgress(p Progress) error {
	if p.UpdatedAt == "" {
		p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO sync_progress
			(game_id,server_id,game_code,game_name,version,hash,status,bytes_done,bytes_total,percent,source,chunk_done,chunk_total,error,updated_at,install_dir)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(game_id) DO UPDATE SET server_id=excluded.server_id, game_code=excluded.game_code, game_name=excluded.game_name, version=excluded.version,
			hash=excluded.hash, status=excluded.status, bytes_done=excluded.bytes_done, bytes_total=excluded.bytes_total,
			percent=excluded.percent, source=excluded.source, chunk_done=excluded.chunk_done, chunk_total=excluded.chunk_total,
			error=excluded.error, updated_at=excluded.updated_at, install_dir=excluded.install_dir`,
			p.GameID, p.ServerID, p.GameCode, p.GameName, p.Version, p.Hash, p.Status, p.BytesDone, p.BytesTotal,
			p.Percent, p.Source, p.ChunkDone, p.ChunkTotal, p.Error, p.UpdatedAt, p.InstallDir)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO sync_progress
		(game_id,server_id,game_code,game_name,version,hash,status,bytes_done,bytes_total,percent,source,chunk_done,chunk_total,error,updated_at,install_dir)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE server_id=VALUES(server_id), game_code=VALUES(game_code), game_name=VALUES(game_name), version=VALUES(version),
		hash=VALUES(hash), status=VALUES(status), bytes_done=VALUES(bytes_done), bytes_total=VALUES(bytes_total),
		percent=VALUES(percent), source=VALUES(source), chunk_done=VALUES(chunk_done), chunk_total=VALUES(chunk_total),
		error=VALUES(error), updated_at=VALUES(updated_at), install_dir=VALUES(install_dir)`,
		p.GameID, p.ServerID, p.GameCode, p.GameName, p.Version, p.Hash, p.Status, p.BytesDone, p.BytesTotal,
		p.Percent, p.Source, p.ChunkDone, p.ChunkTotal, p.Error, p.UpdatedAt, p.InstallDir)
	return err
}

// ChunkDone reports whether a chunk is downloaded (basis for resuming).
func (s *Store) ChunkDone(gameID string, idx int) bool {
	var done int
	err := s.db.QueryRow(`SELECT done FROM game_chunks WHERE game_id=? AND idx=?`, gameID, idx).Scan(&done)
	return err == nil && done == 1
}

// MarkChunk marks a chunk as done.
func (s *Store) MarkChunk(gameID string, idx int) error {
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO game_chunks(game_id,idx,done) VALUES(?,?,1)
			ON CONFLICT(game_id,idx) DO UPDATE SET done=1`, gameID, idx)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO game_chunks(game_id,idx,done) VALUES(?,?,1)
		ON DUPLICATE KEY UPDATE done=1`, gameID, idx)
	return err
}

// ClearChunks resets a game's chunk records (re-download when version/hash changes).
func (s *Store) ClearChunks(gameID string) error {
	_, err := s.db.Exec(`DELETE FROM game_chunks WHERE game_id=?`, gameID)
	return err
}

// DoneChunkCount counts completed chunks.
func (s *Store) DoneChunkCount(gameID string) int {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM game_chunks WHERE game_id=? AND done=1`, gameID).Scan(&n); err != nil {
		return 0
	}
	return n
}

// Installed reports whether the given version/hash is fully installed.
func (s *Store) Installed(gameID, hash string) bool {
	var got string
	err := s.db.QueryRow(`SELECT hash FROM installed_games WHERE game_id=?`, gameID).Scan(&got)
	return err == nil && got == hash
}

// MarkInstalled marks a game as installed.
func (s *Store) MarkInstalled(gameID, hash, dir string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if s.driver == "sqlite" {
		_, err := s.db.Exec(`INSERT INTO installed_games(game_id,hash,install_dir,installed_at) VALUES(?,?,?,?)
			ON CONFLICT(game_id) DO UPDATE SET hash=excluded.hash, install_dir=excluded.install_dir, installed_at=excluded.installed_at`,
			gameID, hash, dir, now)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO installed_games(game_id,hash,install_dir,installed_at) VALUES(?,?,?,?)
		ON DUPLICATE KEY UPDATE hash=VALUES(hash), install_dir=VALUES(install_dir), installed_at=VALUES(installed_at)`,
		gameID, hash, dir, now)
	return err
}

// Ping is used for startup self-check.
func (s *Store) Ping() error {
	if err := s.db.Ping(); err != nil {
		return fmt.Errorf("状态库不可用: %w", err)
	}
	return nil
}
