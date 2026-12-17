// Package store implements game library data storage. SQLite (transitional) or MySQL, sharing one dialect-compatible schema.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"netbar-common/db"
)

const schema = `
CREATE TABLE IF NOT EXISTS games (
  id          VARCHAR(64) PRIMARY KEY,
  code        VARCHAR(64) NOT NULL DEFAULT '',
  name        VARCHAR(255) NOT NULL,
  category    VARCHAR(64) NOT NULL DEFAULT '未分类',
  version     VARCHAR(64) NOT NULL DEFAULT '1.0.0',
  ready       INTEGER     NOT NULL DEFAULT 0,
  visible     INTEGER     NOT NULL DEFAULT 1,
  launch_exe  VARCHAR(255) NOT NULL DEFAULT 'game.exe',
  updated_at  VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS game_versions (
  id         VARCHAR(64) PRIMARY KEY,
  game_id    VARCHAR(64) NOT NULL,
  version    VARCHAR(64) NOT NULL,
  hash       VARCHAR(64) NOT NULL DEFAULT '',
  size       BIGINT      NOT NULL DEFAULT 0,
  source     VARCHAR(32) NOT NULL DEFAULT 'local',
  ready      INTEGER     NOT NULL DEFAULT 0,
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_game_versions_game ON game_versions(game_id, created_at);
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
	// Upgrade older databases: add the asset code column.
	if err := db.EnsureColumns(d, driver, "games", map[string]string{
		"code": "VARCHAR(64) NOT NULL DEFAULT ''",
	}); err != nil {
		d.Close()
		return nil, err
	}
	s := &Store{db: d, driver: driver}
	// Seed demo games on first start (skipped if any already exist; in production the library is maintained by the IDC / admin UI).
	if n := s.countGames(); n == 0 {
		_ = s.UpsertGame("lol", "GAME-LOLSEED1", "英雄联盟", "MOBA", "1.0.0", true)
		_ = s.UpsertGame("genshin", "GAME-GSSEED01", "原神", "RPG", "2.0.0", true)
	}
	return s, nil
}

func (s *Store) Mode() string { return s.driver }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) countGames() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM games`).Scan(&n)
	return n
}

// UpsertGame adds or updates a game; code is the asset identifier (optional).
func (s *Store) UpsertGame(id, code, name, category, version string, ready bool) error {
	return db.Upsert(s.db, s.driver, "games", "id", id,
		[]string{"code", "name", "category", "version", "ready", "visible", "updated_at"},
		[]any{code, name, category, version, boolToInt(ready), 1, time.Now().Format(time.RFC3339)})
}

// UpsertGameFromIDC writes a game asset synced from the IDC into the library and records its version.
// Only one version row is kept per game_id + version (idempotent).
func (s *Store) UpsertGameFromIDC(id, code, name, version, hash string, size int64, category string) error {
	if id == "" {
		return fmt.Errorf("游戏 id 必填")
	}
	if version == "" {
		version = "1.0.0"
	}
	if category == "" {
		category = "未分类"
	}
	// An asset in place is considered ready (a callback sets ready after real distribution completes).
	if err := db.Upsert(s.db, s.driver, "games", "id", id,
		[]string{"code", "name", "category", "version", "ready", "visible", "updated_at"},
		[]any{code, name, category, version, 1, 1, time.Now().Format(time.RFC3339)}); err != nil {
		return err
	}
	now := time.Now()
	versionID := fmt.Sprintf("GV-%s-%s", id, version)
	return db.Upsert(s.db, s.driver, "game_versions", "id", versionID,
		[]string{"game_id", "version", "hash", "size", "source", "ready", "created_at"},
		[]any{id, version, hash, size, "idc", 1, now.Format(time.RFC3339)})
}

// GameVersions lists game versions, filterable by game, up to 100 records.
func (s *Store) GameVersions(gameID string) ([]map[string]any, error) {
	query := `SELECT id, game_id, version, hash, size, source, ready, created_at FROM game_versions`
	args := []any{}
	if gameID != "" {
		query += ` WHERE game_id=?`
		args = append(args, gameID)
	}
	query += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, gid, version, hash, source, createdAt string
		var size int64
		var ready int
		if err := rows.Scan(&id, &gid, &version, &hash, &size, &source, &ready, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "game_id": gid, "version": version, "hash": hash,
			"size": size, "source": source, "ready": ready == 1, "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// Games lists the game library, optionally filtering by visible.
func (s *Store) Games(visibleOnly bool) ([]map[string]any, error) {
	query := `SELECT id, code, name, category, version, ready, visible FROM games`
	if visibleOnly {
		query += ` WHERE visible=1`
	}
	query += ` ORDER BY category, id`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, code, name, category, version string
		var ready, visible int
		if err := rows.Scan(&id, &code, &name, &category, &version, &ready, &visible); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "code": code, "name": name, "category": category, "version": version,
			"ready": ready == 1, "visible": visible == 1,
		})
	}
	return out, rows.Err()
}

// ValidateLaunch validates a launch: the game must exist, be ready, and be visible.
func (s *Store) ValidateLaunch(gameID string) (map[string]any, error) {
	var id, code, name, category, version string
	var ready, visible int
	err := s.db.QueryRow(`SELECT id, code, name, category, version, ready, visible FROM games WHERE id=?`, gameID).
		Scan(&id, &code, &name, &category, &version, &ready, &visible)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("游戏 %s 不在游戏库中", gameID)
	}
	if err != nil {
		return nil, err
	}
	if visible == 0 {
		return nil, fmt.Errorf("游戏 %s 已下架", gameID)
	}
	if ready == 0 {
		return nil, fmt.Errorf("游戏 %s 尚未就绪（更新中或未同步）", gameID)
	}
	return map[string]any{"id": id, "code": code, "name": name, "category": category, "version": version}, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
