// Package store manages IDC resources. Three modes, in priority order:
//  1. mysqlDSN set → MySQL (production)
//  2. sqlitePath set → SQLite (local/transitional, pure-Go driver, no CGO)
//  3. neither set → local files + in-memory index (fallback)
package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
	"y-IDC/protocol"
)

const mysqlSchema = `
CREATE TABLE IF NOT EXISTS resources (
  id        VARCHAR(160) NOT NULL PRIMARY KEY,
  code      VARCHAR(64)  NOT NULL DEFAULT '',
  source    VARCHAR(64)  NOT NULL DEFAULT '',
  kind      VARCHAR(32)  NOT NULL,
  name      VARCHAR(255) NOT NULL,
  lang      VARCHAR(32)  NOT NULL DEFAULT '',
  version   VARCHAR(64)  NOT NULL,
  hash      VARCHAR(64)  NOT NULL,
  size      BIGINT       NOT NULL,
  origin    VARCHAR(255) NOT NULL,
  data      LONGBLOB     NOT NULL,
  category  VARCHAR(64)  NOT NULL DEFAULT '',
  platform  VARCHAR(16)  NOT NULL DEFAULT '',
  launch_type VARCHAR(16) NOT NULL DEFAULT '',
  target    VARCHAR(512) NOT NULL DEFAULT '',
  launch_args VARCHAR(512) NOT NULL DEFAULT '',
  description VARCHAR(1024) NOT NULL DEFAULT '',
  icon      VARCHAR(255) NOT NULL DEFAULT '',
  developer VARCHAR(255) NOT NULL DEFAULT '',
  requirements VARCHAR(1024) NOT NULL DEFAULT '',
  screenshots TEXT,
  tags TEXT,
  game_url  VARCHAR(1024) NOT NULL DEFAULT '',
  hot       TINYINT(1)   NOT NULL DEFAULT 0,
  hot_score INT          NOT NULL DEFAULT 0,
  sales     INT          NOT NULL DEFAULT 0,
  created_at TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_kind (kind),
  INDEX idx_code (code),
  INDEX idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
`

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS resources (
  id         TEXT PRIMARY KEY,
  code       TEXT NOT NULL DEFAULT '',
  source     TEXT NOT NULL DEFAULT '',
  kind       TEXT NOT NULL,
  name       TEXT NOT NULL,
  lang       TEXT NOT NULL DEFAULT '',
  version    TEXT NOT NULL,
  hash       TEXT NOT NULL,
  size       INTEGER NOT NULL,
  origin     TEXT NOT NULL,
  data       BLOB NOT NULL,
  category   TEXT NOT NULL DEFAULT '',
  platform   TEXT NOT NULL DEFAULT '',
  launch_type TEXT NOT NULL DEFAULT '',
  target     TEXT NOT NULL DEFAULT '',
  launch_args TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  icon       TEXT NOT NULL DEFAULT '',
  developer  TEXT NOT NULL DEFAULT '',
  requirements TEXT NOT NULL DEFAULT '',
  screenshots TEXT NOT NULL DEFAULT '',
  tags TEXT NOT NULL DEFAULT '',
  game_url TEXT NOT NULL DEFAULT '',
  hot        INTEGER NOT NULL DEFAULT 0,
  hot_score  INTEGER NOT NULL DEFAULT 0,
  sales      INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
`

// sqliteIndexes must be created AFTER ensureColumns: an old database may not
// have the code column yet, and CREATE INDEX ... (code) would fail at startup.
const sqliteIndexes = `
CREATE INDEX IF NOT EXISTS idx_kind ON resources(kind);
CREATE INDEX IF NOT EXISTS idx_code ON resources(code);
CREATE INDEX IF NOT EXISTS idx_created ON resources(created_at);
`

// kvSchema is the lightweight entity table (sessions/themes/patches/servers/machines) with JSON values.
// A single table, shared by all three modes (MySQL/SQLite/file), keeps get/put/list logic uniform.
const mysqlKVSchema = `
CREATE TABLE IF NOT EXISTS idc_kv (
  k VARCHAR(255) NOT NULL PRIMARY KEY,
  v LONGBLOB NOT NULL,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
`
const sqliteKVSchema = `
CREATE TABLE IF NOT EXISTS idc_kv (
  k TEXT PRIMARY KEY,
  v BLOB NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
`

// Store is the resource repository. A non-nil db means database mode (MySQL or SQLite); otherwise it uses root/meta.json + root/files/.
type Store struct {
	mu      sync.RWMutex
	root    string
	fileDir string
	items   map[string]*protocol.Resource
	db      *sql.DB
	driver  string // "mysql" or "sqlite"
	// kv holds lightweight entities (sessions, servers, machines, themes, patches); persisted to kv.json in file mode.
	kv map[string][]byte
}

// Open opens the repository.
//   - dsn set: MySQL, e.g. root:pass@tcp(127.0.0.1:3306)/netbar?charset=utf8mb4&parseTime=true
//   - else dbPath set: SQLite (data/idcd.db is the usual choice)
//   - neither set: file fallback mode
func Open(root, dbPath, dsn string) (*Store, error) {
	fileDir := filepath.Join(root, "files")
	if err := os.MkdirAll(fileDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{root: root, fileDir: fileDir, items: map[string]*protocol.Resource{}, kv: map[string][]byte{}}

	if strings.TrimSpace(dsn) != "" {
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			return nil, err
		}
		if err := db.Ping(); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.Exec(mysqlSchema); err != nil {
			db.Close()
			return nil, err
		}
		if err := ensureColumns(db, "mysql"); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.Exec(mysqlKVSchema); err != nil {
			db.Close()
			return nil, err
		}
		s.db = db
		s.driver = "mysql"
		return s, nil
	}

	if strings.TrimSpace(dbPath) != "" {
		if dir := filepath.Dir(dbPath); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
		db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
		if err != nil {
			return nil, err
		}
		if err := db.Ping(); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.Exec(sqliteSchema); err != nil {
			db.Close()
			return nil, err
		}
		if err := ensureColumns(db, "sqlite"); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.Exec(sqliteIndexes); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.Exec(sqliteKVSchema); err != nil {
			db.Close()
			return nil, err
		}
		s.db = db
		s.driver = "sqlite"
		return s, nil
	}

	metaPath := filepath.Join(root, "meta.json")
	if b, err := os.ReadFile(metaPath); err == nil {
		var list []*protocol.Resource
		if err := json.Unmarshal(b, &list); err == nil {
			for _, r := range list {
				s.items[r.ID] = r
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "kv.json")); err == nil {
		_ = json.Unmarshal(b, &s.kv)
	}
	return s, nil
}

// ensureColumns adds newer columns to old databases so SELECTs keep working after upgrades.
// Each column is altered independently; errors for existing columns are ignored.
func ensureColumns(db *sql.DB, driver string) error {
	defs := []struct{ name, typ string }{
		{"code", "VARCHAR(64)"},
		{"platform", "VARCHAR(16)"},
		{"source", "VARCHAR(64)"},
		{"launch_args", "VARCHAR(512)"},
		{"description", "VARCHAR(1024)"},
		{"icon", "VARCHAR(255)"},
		{"developer", "VARCHAR(255)"},
		{"requirements", "VARCHAR(1024)"},
		{"screenshots", "TEXT"},
		{"tags", "TEXT"},
		{"game_url", "VARCHAR(1024)"},
		{"hot", "TINYINT(1)"},
		{"hot_score", "INT"},
		{"sales", "INT"},
	}
	for _, d := range defs {
		stmt := "ALTER TABLE resources ADD COLUMN " + d.name + " " + d.typ
		if driver == "sqlite" {
			stmt = "ALTER TABLE resources ADD COLUMN " + d.name + " " + d.typ + " NOT NULL DEFAULT ''"
			if d.name == "hot" || d.name == "hot_score" || d.name == "sales" {
				stmt = "ALTER TABLE resources ADD COLUMN " + d.name + " INTEGER NOT NULL DEFAULT 0"
			}
		} else {
			stmt += " NOT NULL DEFAULT ''"
			if d.name == "hot" || d.name == "hot_score" || d.name == "sales" {
				stmt = "ALTER TABLE resources ADD COLUMN " + d.name + " " + d.typ + " NOT NULL DEFAULT 0"
			}
		}
		_, _ = db.Exec(stmt)
	}
	return nil
}

// Mode reports the current storage mode for health checks.
func (s *Store) Mode() string {
	if s.db != nil {
		return s.driver
	}
	return "file"
}

// Close releases the database connection.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// saveLocked writes the file-mode index; the caller must hold the write lock.
func (s *Store) saveLocked() error {
	list := make([]*protocol.Resource, 0, len(s.items))
	for _, r := range s.items {
		list = append(list, r)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.root, "meta.json"), b, 0o644)
}

func makeID(kind protocol.ResourceKind, hash, version string) string {
	id := string(kind) + "_" + hash[:12]
	if version != "" {
		id += "_" + version
	}
	return id
}

// codeExists reports whether a code is already used by another resource.
func (s *Store) codeExists(code, selfID string) bool {
	if code == "" {
		return false
	}
	if s.db != nil {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM resources WHERE code=? AND id<>?`, code, selfID).Scan(&n); err != nil {
			return false
		}
		return n > 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, r := range s.items {
		if id != selfID && strings.EqualFold(r.Code, code) {
			return true
		}
	}
	return false
}

// uniqueCode appends -2/-3 to a derived code until it is free; custom codes are never rewritten.
func uniqueCode(code string, exists func(string) bool) string {
	if !exists(code) {
		return code
	}
	for i := 2; i < 1000; i++ {
		next := fmt.Sprintf("%s-%d", code, i)
		if !exists(next) {
			return next
		}
	}
	return code
}

// EnsureCodes backfills codes for resources in old databases that have none (idempotent).
func (s *Store) EnsureCodes() error {
	if s.db != nil {
		rows, err := s.db.Query(`SELECT id,kind,launch_type,name,target,code FROM resources`)
		if err != nil {
			return err
		}
		type row struct {
			id, kind, launchType, name, target, code string
		}
		var items []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.kind, &r.launchType, &r.name, &r.target, &r.code); err == nil {
				items = append(items, r)
			}
		}
		rows.Close()
		for _, r := range items {
			if r.code != "" {
				continue
			}
			code := protocol.ResourceCode(protocol.ResourceKind(r.kind), protocol.LaunchType(r.launchType), r.name, r.target)
			if code == "" {
				continue
			}
			code = uniqueCode(code, func(c string) bool { return s.codeExists(c, r.id) })
			if _, err := s.db.Exec(`UPDATE resources SET code=? WHERE id=?`, code, r.id); err != nil {
				return err
			}
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.items {
		if r.Code != "" {
			continue
		}
		code := uniqueCode(protocol.ResourceCode(r.Kind, r.LaunchType, r.Name, r.Target), func(c string) bool {
			return s.codeExists(c, id)
		})
		r.Code = code
		s.items[id] = r
	}
	return s.saveLocked()
}

// Meta is extra resource metadata: code, menu group, launch type/target, launch args, and game details.
type Meta struct {
	Code        string
	Source      string // upstream origin site of an imported entry (e.g. 17yoo/4399)
	Category    string
	Platform    string
	LaunchType  protocol.LaunchType
	Target      string
	LaunchArgs  string
	Description string
	Icon        string
	Developer   string
	Hot         bool
	// Requirements is the config-requirements text on the game detail page.
	Requirements string
	// Screenshots is the screenshot URL list on the game detail page (stored as JSON text).
	Screenshots []string
	// Tags are display tags (stored as JSON text).
	Tags []string
	// GameURL is the actual playable URL of the game.
	GameURL string
	// HotScore is the popularity score (higher is hotter), used for leaderboard ordering.
	HotScore int
	// Sales is the play/sales count, the secondary leaderboard sort key.
	Sales int
}

// screenshotsJSON serializes a screenshot/tag list into a JSON text column; empty lists become "".
func screenshotsJSON(list []string) string {
	if len(list) == 0 {
		return ""
	}
	b, err := json.Marshal(list)
	if err != nil {
		return ""
	}
	return string(b)
}

// parseScreenshots restores a JSON text column into a screenshot/tag list.
func parseScreenshots(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(s), &list); err != nil {
		return nil
	}
	return list
}

// Add stores a new resource and computes its SHA-256. In MySQL mode both metadata and bytes go to the database.
// When meta is empty, defaults are chosen by kind (game/app both use file launch).
func (s *Store) Add(kind protocol.ResourceKind, name, lang, version, origin string, data []byte, meta Meta) (*protocol.Resource, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("name is required")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	id := makeID(kind, hash, version)

	launchType := meta.LaunchType
	if launchType == "" {
		launchType = protocol.LaunchFile
	}
	platform := protocol.NormalizePlatform(meta.Platform)
	if platform == "" && (kind == protocol.KindGame || kind == protocol.KindApp) {
		platform = protocol.PlatformWindows
	}
	category := meta.Category
	target := meta.Target
	hot := 0
	if meta.Hot {
		hot = 1
	}
	code, err := protocol.NormalizeCode(meta.Code)
	if err != nil {
		return nil, err
	}
	if code == "" {
		code = protocol.ResourceCode(kind, launchType, name, target)
	}
	if s.codeExists(code, id) {
		return nil, fmt.Errorf("资源编号 %s 已被其它资源使用", code)
	}

	if s.db != nil {
		r := &protocol.Resource{
			ID: id, Code: code, Source: meta.Source, Kind: kind, Name: name, Lang: lang, Version: version,
			Hash: hash, Size: int64(len(data)), Origin: origin,
			Category: category, Platform: platform, LaunchType: launchType, Target: target,
			LaunchArgs: meta.LaunchArgs, Description: meta.Description,
			Icon: meta.Icon, Developer: meta.Developer, Hot: meta.Hot, HotScore: meta.HotScore, Sales: meta.Sales,
			Requirements: meta.Requirements, Screenshots: meta.Screenshots,
			Tags: meta.Tags, GameURL: meta.GameURL,
		}
		var upsertErr error
		if s.driver == "sqlite" {
			_, upsertErr = s.db.Exec(`INSERT INTO resources
				(id,code,source,kind,name,lang,version,hash,size,origin,data,category,platform,launch_type,target,launch_args,description,icon,developer,requirements,screenshots,tags,game_url,hot,hot_score,sales)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(id) DO UPDATE SET name=excluded.name, lang=excluded.lang, version=excluded.version,
				hash=excluded.hash, size=excluded.size, origin=excluded.origin, data=excluded.data, code=excluded.code, source=excluded.source,
				category=excluded.category, platform=excluded.platform, launch_type=excluded.launch_type, target=excluded.target,
				launch_args=excluded.launch_args, description=excluded.description, icon=excluded.icon,
				developer=excluded.developer, requirements=excluded.requirements, screenshots=excluded.screenshots,
				tags=excluded.tags, game_url=excluded.game_url, hot=excluded.hot, hot_score=excluded.hot_score, sales=excluded.sales, created_at=datetime('now')`,
				r.ID, r.Code, r.Source, string(r.Kind), r.Name, r.Lang, r.Version, r.Hash, r.Size, r.Origin, data,
				r.Category, string(r.Platform), string(r.LaunchType), r.Target, r.LaunchArgs, r.Description, r.Icon, r.Developer,
				r.Requirements, screenshotsJSON(r.Screenshots), screenshotsJSON(r.Tags), r.GameURL, hot, r.HotScore, r.Sales)
		} else {
			_, upsertErr = s.db.Exec(`INSERT INTO resources
				(id,code,source,kind,name,lang,version,hash,size,origin,data,category,platform,launch_type,target,launch_args,description,icon,developer,requirements,screenshots,tags,game_url,hot,hot_score,sales)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON DUPLICATE KEY UPDATE name=VALUES(name), lang=VALUES(lang), version=VALUES(version),
				hash=VALUES(hash), size=VALUES(size), origin=VALUES(origin), data=VALUES(data), code=VALUES(code), source=VALUES(source),
				category=VALUES(category), platform=VALUES(platform), launch_type=VALUES(launch_type), target=VALUES(target),
				launch_args=VALUES(launch_args), description=VALUES(description), icon=VALUES(icon),
				developer=VALUES(developer), requirements=VALUES(requirements), screenshots=VALUES(screenshots),
				tags=VALUES(tags), game_url=VALUES(game_url), hot=VALUES(hot), hot_score=VALUES(hot_score), sales=VALUES(sales), created_at=CURRENT_TIMESTAMP`,
				r.ID, r.Code, r.Source, string(r.Kind), r.Name, r.Lang, r.Version, r.Hash, r.Size, r.Origin, data,
				r.Category, string(r.Platform), string(r.LaunchType), r.Target, r.LaunchArgs, r.Description, r.Icon, r.Developer,
				r.Requirements, screenshotsJSON(r.Screenshots), screenshotsJSON(r.Tags), r.GameURL, hot, r.HotScore, r.Sales)
		}
		if upsertErr != nil {
			return nil, upsertErr
		}
		return r, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.items[id]; exists {
		return s.items[id], nil
	}
	path := filepath.Join(s.fileDir, id)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	r := &protocol.Resource{
		ID: id, Code: code, Source: meta.Source, Kind: kind, Name: name, Lang: lang, Version: version,
		Hash: hash, Size: int64(len(data)), Origin: origin,
		Category: category, Platform: platform, LaunchType: launchType, Target: target,
		LaunchArgs: meta.LaunchArgs, Description: meta.Description,
		Icon: meta.Icon, Developer: meta.Developer, Hot: meta.Hot, HotScore: meta.HotScore, Sales: meta.Sales,
		Requirements: meta.Requirements, Screenshots: meta.Screenshots,
		Tags: meta.Tags, GameURL: meta.GameURL,
	}
	s.items[id] = r
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return r, nil
}

// Get reads a resource's metadata and file bytes.
func (s *Store) Get(id string) (*protocol.Resource, []byte, error) {
	if s.db != nil {
		r := &protocol.Resource{}
		var kind, launchType, platform string
		var hot int
		var data []byte
		err := s.db.QueryRow(`SELECT id,code,source,kind,name,lang,version,hash,size,origin,data,category,platform,launch_type,target,launch_args,description,icon,developer,hot,hot_score,sales FROM resources WHERE id=?`, id).
			Scan(&r.ID, &r.Code, &r.Source, &kind, &r.Name, &r.Lang, &r.Version, &r.Hash, &r.Size, &r.Origin, &data,
				&r.Category, &platform, &launchType, &r.Target, &r.LaunchArgs, &r.Description, &r.Icon, &r.Developer, &hot, &r.HotScore, &r.Sales)
		if err != nil {
			return nil, nil, err
		}
		r.Kind = protocol.ResourceKind(kind)
		r.LaunchType = protocol.LaunchType(launchType)
		r.Platform = protocol.Platform(platform)
		r.Hot = hot != 0
		return r, data, nil
	}

	s.mu.RLock()
	r, ok := s.items[id]
	s.mu.RUnlock()
	if !ok {
		return nil, nil, os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(s.fileDir, id))
	if err != nil {
		return nil, nil, err
	}
	return r, b, nil
}

// List returns the resource manifest.
func (s *Store) List() *protocol.Manifest {
	if s.db != nil {
		list := make([]protocol.Resource, 0)
		rows, err := s.db.Query(`SELECT id,code,source,kind,name,lang,version,hash,size,origin,category,platform,launch_type,target,launch_args,description,icon,developer,requirements,screenshots,tags,game_url,hot,hot_score,sales FROM resources ORDER BY id`)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				r := protocol.Resource{}
				var kind, launchType, platform string
				var hot int
				var screenshots, tags string
				if err := rows.Scan(&r.ID, &r.Code, &r.Source, &kind, &r.Name, &r.Lang, &r.Version, &r.Hash, &r.Size, &r.Origin,
					&r.Category, &platform, &launchType, &r.Target, &r.LaunchArgs, &r.Description, &r.Icon, &r.Developer,
					&r.Requirements, &screenshots, &tags, &r.GameURL, &hot, &r.HotScore, &r.Sales); err == nil {
					r.Kind = protocol.ResourceKind(kind)
					r.LaunchType = protocol.LaunchType(launchType)
					r.Platform = protocol.Platform(platform)
					r.Screenshots = parseScreenshots(screenshots)
					r.Tags = parseScreenshots(tags)
					r.Hot = hot != 0
					list = append(list, r)
				}
			}
		}
		menuTree, _ := s.GetMenuTree()
		return &protocol.Manifest{GeneratedAt: time.Now().UTC().Format(time.RFC3339), Resources: list, MenuTree: menuTree, Packages: s.enabledPackages()}
	}

	s.mu.RLock()
	list := make([]protocol.Resource, 0, len(s.items))
	for _, r := range s.items {
		list = append(list, *r)
	}
	s.mu.RUnlock()
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	menuTree, _ := s.GetMenuTree()
	return &protocol.Manifest{GeneratedAt: time.Now().UTC().Format(time.RFC3339), Resources: list, MenuTree: menuTree, Packages: s.enabledPackages()}
}

// enabledPackages returns the update packages store servers should install (disabled ones are omitted from the manifest).
func (s *Store) enabledPackages() []protocol.PackageRecord {
	pkgs, err := s.ListPackages()
	if err != nil {
		return nil
	}
	out := make([]protocol.PackageRecord, 0, len(pkgs))
	for _, p := range pkgs {
		if p.Enabled {
			out = append(out, p)
		}
	}
	return out
}

// AddURL registers a web-only entry (no file upload): clicking it opens target in the default browser.
// It shares the manifest with games and app packages; clients do not distinguish sources.
// meta carries the code and display details (description/developer/icon/requirements/screenshots), all persisted.
func (s *Store) AddURL(kind protocol.ResourceKind, name, target, version string, meta Meta) (*protocol.Resource, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("name is required")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, errors.New("target url is required")
	}
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return nil, errors.New("target url must start with http:// or https://")
	}
	if version == "" {
		version = "1"
	}
	// URL entries have no file bytes, so target feeds the hash to keep same-name/different-URL entries distinct.
	sum := sha256.Sum256([]byte(target))
	hash := hex.EncodeToString(sum[:])
	id := makeID(kind, hash, version)
	code, err := protocol.NormalizeCode(meta.Code)
	if err != nil {
		return nil, err
	}
	if code == "" {
		code = protocol.ResourceCode(kind, protocol.LaunchURL, name, target)
	}
	if s.codeExists(code, id) {
		return nil, fmt.Errorf("资源编号 %s 已被其它资源使用", code)
	}
	hot := 0
	if meta.Hot {
		hot = 1
	}

	r := &protocol.Resource{
		ID: id, Code: code, Source: meta.Source, Kind: kind, Name: name, Lang: "", Version: version,
		Hash: hash, Size: 0, Origin: target,
		Category: meta.Category, Platform: protocol.NormalizePlatform(meta.Platform), LaunchType: protocol.LaunchURL, Target: target,
		LaunchArgs: meta.LaunchArgs, Description: meta.Description,
		Icon: meta.Icon, Developer: meta.Developer, Hot: meta.Hot, HotScore: meta.HotScore, Sales: meta.Sales,
		Requirements: meta.Requirements, Screenshots: meta.Screenshots,
		Tags: meta.Tags, GameURL: meta.GameURL,
	}

	if s.db != nil {
		var upsertErr error
		if s.driver == "sqlite" {
			_, upsertErr = s.db.Exec(`INSERT INTO resources
				(id,code,source,kind,name,lang,version,hash,size,origin,data,category,platform,launch_type,target,launch_args,description,icon,developer,requirements,screenshots,tags,game_url,hot,hot_score,sales)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(id) DO UPDATE SET name=excluded.name, version=excluded.version,
				hash=excluded.hash, size=excluded.size, origin=excluded.origin, data=excluded.data, code=excluded.code, source=excluded.source,
				category=excluded.category, platform=excluded.platform, launch_type=excluded.launch_type, target=excluded.target,
				launch_args=excluded.launch_args, description=excluded.description, icon=excluded.icon,
				developer=excluded.developer, requirements=excluded.requirements, screenshots=excluded.screenshots,
				tags=excluded.tags, game_url=excluded.game_url, hot=excluded.hot, hot_score=excluded.hot_score, sales=excluded.sales, created_at=datetime('now')`,
				r.ID, r.Code, r.Source, string(r.Kind), r.Name, r.Lang, r.Version, r.Hash, r.Size, r.Origin, []byte{},
				r.Category, string(r.Platform), string(r.LaunchType), r.Target, r.LaunchArgs, r.Description, r.Icon, r.Developer,
				r.Requirements, screenshotsJSON(r.Screenshots), screenshotsJSON(r.Tags), r.GameURL, hot, r.HotScore, r.Sales)
		} else {
			_, upsertErr = s.db.Exec(`INSERT INTO resources
				(id,code,source,kind,name,lang,version,hash,size,origin,data,category,platform,launch_type,target,launch_args,description,icon,developer,requirements,screenshots,tags,game_url,hot,hot_score,sales)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON DUPLICATE KEY UPDATE name=VALUES(name), version=VALUES(version),
				hash=VALUES(hash), size=VALUES(size), origin=VALUES(origin), data=VALUES(data), code=VALUES(code), source=VALUES(source),
				category=VALUES(category), platform=VALUES(platform), launch_type=VALUES(launch_type), target=VALUES(target),
				launch_args=VALUES(launch_args), description=VALUES(description), icon=VALUES(icon),
				developer=VALUES(developer), requirements=VALUES(requirements), screenshots=VALUES(screenshots),
				tags=VALUES(tags), game_url=VALUES(game_url), hot=VALUES(hot), hot_score=VALUES(hot_score), sales=VALUES(sales), created_at=CURRENT_TIMESTAMP`,
				r.ID, r.Code, r.Source, string(r.Kind), r.Name, r.Lang, r.Version, r.Hash, r.Size, r.Origin, []byte{},
				r.Category, string(r.Platform), string(r.LaunchType), r.Target, r.LaunchArgs, r.Description, r.Icon, r.Developer,
				r.Requirements, screenshotsJSON(r.Screenshots), screenshotsJSON(r.Tags), r.GameURL, hot, r.HotScore, r.Sales)
		}
		if upsertErr != nil {
			return nil, upsertErr
		}
		return r, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[id] = r
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return r, nil
}

// UpdateMeta updates resource metadata (code/name/category/launch args/details) without touching the file bytes.
// Used by the frontend to edit codes and game details without re-uploading the file.
func (s *Store) UpdateMeta(id string, meta Meta, name string) error {
	hot := 0
	if meta.Hot {
		hot = 1
	}
	code, err := protocol.NormalizeCode(meta.Code)
	if err != nil {
		return err
	}
	if s.db != nil {
		if code != "" && s.codeExists(code, id) {
			return fmt.Errorf("资源编号 %s 已被其它资源使用", code)
		}
		platform := protocol.NormalizePlatform(meta.Platform)
		_, err := s.db.Exec(`UPDATE resources SET code=?, source=CASE WHEN ?='' THEN source ELSE ? END, name=?,category=?,platform=CASE WHEN ?='' THEN platform ELSE ? END,launch_args=?,description=?,icon=?,developer=?,requirements=?,screenshots=?,tags=?,game_url=?,hot=?,hot_score=?,sales=? WHERE id=?`,
			code, meta.Source, meta.Source, name, meta.Category, string(platform), string(platform), meta.LaunchArgs, meta.Description, meta.Icon, meta.Developer,
			meta.Requirements, screenshotsJSON(meta.Screenshots), screenshotsJSON(meta.Tags), meta.GameURL, hot, meta.HotScore, meta.Sales, id)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return os.ErrNotExist
	}
	if code != "" && s.codeExists(code, id) {
		return fmt.Errorf("资源编号 %s 已被其它资源使用", code)
	}
	if name != "" {
		r.Name = name
	}
	if code != "" {
		r.Code = code
	}
	if meta.Source != "" {
		r.Source = meta.Source
	}
	r.Category = meta.Category
	if p := protocol.NormalizePlatform(meta.Platform); p != "" {
		r.Platform = p
	}
	r.LaunchArgs = meta.LaunchArgs
	r.Description = meta.Description
	r.Icon = meta.Icon
	r.Developer = meta.Developer
	r.Requirements = meta.Requirements
	r.Screenshots = meta.Screenshots
	r.Tags = meta.Tags
	r.GameURL = meta.GameURL
	r.Hot = meta.Hot
	r.HotScore = meta.HotScore
	r.Sales = meta.Sales
	return s.saveLocked()
}

// UpdateRankByCode updates only hot score/sales by resource code (for leaderboard sync), leaving other fields untouched.
// Returns the number of resources actually updated. code is normalized first (trimmed, uppercased).
func (s *Store) UpdateRankByCode(code string, hotScore, sales int) (int, error) {
	code, err := protocol.NormalizeCode(code)
	if err != nil || code == "" {
		return 0, err
	}
	if s.db != nil {
		res, err := s.db.Exec(`UPDATE resources SET hot_score=?, sales=? WHERE code=?`, hotScore, sales, code)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		return int(n), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := 0
	for _, r := range s.items {
		if r.Code == code {
			r.HotScore = hotScore
			r.Sales = sales
			updated++
		}
	}
	if updated > 0 {
		return updated, s.saveLocked()
	}
	return 0, nil
}

// Delete removes a resource, used by the frontend admin UI.
func (s *Store) Delete(id string) error {
	if s.db != nil {
		_, err := s.db.Exec(`DELETE FROM resources WHERE id=?`, id)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[id]; !ok {
		return os.ErrNotExist
	}
	delete(s.items, id)
	if err := os.Remove(filepath.Join(s.fileDir, id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return s.saveLocked()
}

// ConfigID returns the fixed resource ID for a config kind (singleton).
func ConfigID(name string) string { return "config_" + name }

// configCode returns the stable resource code for a config area, e.g. CFG-LAYOUT.
func configCode(name string) string {
	return "CFG-" + strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(name), "-", "_"))
}

// GetConfig reads a JSON config; returns nil, false when absent.
func (s *Store) GetConfig(name string) ([]byte, bool, error) {
	_, data, err := s.Get(ConfigID(name))
	if err != nil {
		if os.IsNotExist(err) || err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// SetConfig writes a JSON config (singleton, fixed ID overwrite). name allows only letters, digits, and underscores.
func (s *Store) SetConfig(name string, data []byte) error {
	id := ConfigID(name)
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	origin := name + ".json"

	if s.db != nil {
		if s.driver == "sqlite" {
			_, err := s.db.Exec(`INSERT INTO resources
				(id,code,kind,name,lang,version,hash,size,origin,data,category,launch_type,target,launch_args,description,icon,developer,hot)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(id) DO UPDATE SET name=excluded.name, hash=excluded.hash, size=excluded.size,
				origin=excluded.origin, data=excluded.data, code=excluded.code, created_at=datetime('now')`,
				id, configCode(name), "config", name, "", "1", hash, len(data), origin, data, "", "", "", "", "", "", "", 0)
			return err
		}
		_, err := s.db.Exec(`INSERT INTO resources
			(id,code,kind,name,lang,version,hash,size,origin,data,category,launch_type,target,launch_args,description,icon,developer,hot)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON DUPLICATE KEY UPDATE name=VALUES(name), hash=VALUES(hash), size=VALUES(size),
			origin=VALUES(origin), data=VALUES(data), code=VALUES(code), created_at=CURRENT_TIMESTAMP`,
			id, configCode(name), "config", name, "", "1", hash, len(data), origin, data, "", "", "", "", "", "", "", 0)
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.WriteFile(filepath.Join(s.fileDir, id), data, 0o644); err != nil {
		return err
	}
	s.items[id] = &protocol.Resource{
		ID: id, Code: configCode(name), Kind: "config", Name: name, Version: "1",
		Hash: hash, Size: int64(len(data)), Origin: origin, LaunchType: protocol.LaunchFile,
	}
	return s.saveLocked()
}
