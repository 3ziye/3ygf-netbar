// Package store is portal-ui's data storage: client events and remote commands.
// SQLite (transitional) or MySQL, using one dialect-compatible schema.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"netbar-common/db"
	"netbar-common/repo"
)

// groupSeq guarantees unique group IDs even on platforms with coarse clocks.
var groupSeq atomic.Int64

// allGroupID is the fixed ID of the built-in "all games" group. Unlike groups
// made by CreateGroup, it never changes, so bootstrap code can rely on it.
const allGroupID = "all"

const schema = `
CREATE TABLE IF NOT EXISTS events (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL DEFAULT '',
  type       VARCHAR(32) NOT NULL,
  payload    VARCHAR(2048) NOT NULL DEFAULT '{}',
  created_at VARCHAR(40) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_events_created ON events(created_at);
CREATE TABLE IF NOT EXISTS commands (
  id         VARCHAR(64) PRIMARY KEY,
  machine_id VARCHAR(64) NOT NULL,
  action     VARCHAR(32) NOT NULL,
  payload    VARCHAR(1024) NOT NULL DEFAULT '{}',
  status     VARCHAR(16) NOT NULL DEFAULT 'pending',
  result     VARCHAR(255) NOT NULL DEFAULT '',
  created_at VARCHAR(40) NOT NULL,
  acked_at   VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_commands_machine ON commands(machine_id, status);
CREATE TABLE IF NOT EXISTS alert_dispatches (
  machine_id VARCHAR(64) NOT NULL,
  alert_id   VARCHAR(64) NOT NULL,
  created_at VARCHAR(40) NOT NULL,
  PRIMARY KEY (machine_id, alert_id)
);
CREATE TABLE IF NOT EXISTS groups (
  id          VARCHAR(64) PRIMARY KEY,
  name        VARCHAR(128) NOT NULL,
  disk_image  VARCHAR(255) NOT NULL DEFAULT '',
  description VARCHAR(512) NOT NULL DEFAULT '',
  created_at  VARCHAR(40) NOT NULL
);
CREATE TABLE IF NOT EXISTS group_games (
  group_id   VARCHAR(64) NOT NULL,
  game_id    VARCHAR(64) NOT NULL,
  sort_order INT NOT NULL DEFAULT 0,
  PRIMARY KEY (group_id, game_id)
);
CREATE TABLE IF NOT EXISTS group_members (
  machine_id VARCHAR(64) PRIMARY KEY,
  group_id   VARCHAR(64) NOT NULL
);
CREATE TABLE IF NOT EXISTS games (
  id       VARCHAR(64) PRIMARY KEY,
  name     VARCHAR(255) NOT NULL DEFAULT '',
  category VARCHAR(128) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS auth_grants (
  user_id    VARCHAR(64) NOT NULL,
  store_id   VARCHAR(64) NOT NULL,
  role       VARCHAR(16) NOT NULL,
  account    VARCHAR(128) NOT NULL DEFAULT '',
  created_at VARCHAR(40) NOT NULL,
  updated_at VARCHAR(40) NOT NULL,
  PRIMARY KEY (user_id, store_id)
);
CREATE TABLE IF NOT EXISTS auth_passwords (
  user_id        VARCHAR(64) PRIMARY KEY,
  password_hash  VARCHAR(255) NOT NULL,
  must_change    INTEGER NOT NULL DEFAULT 0,
  updated_at     VARCHAR(40) NOT NULL
);
CREATE TABLE IF NOT EXISTS auth_ends (
  end_id      VARCHAR(64) PRIMARY KEY,
  kind        VARCHAR(16) NOT NULL,
  secret_hash VARCHAR(64) NOT NULL,
  enabled     INTEGER NOT NULL DEFAULT 1,
  created_at  VARCHAR(40) NOT NULL,
  rotated_at  VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS auth_tokens (
  token_hash VARCHAR(64) PRIMARY KEY,
  prefix     VARCHAR(8) NOT NULL,
  subject_id VARCHAR(64) NOT NULL,
  role       VARCHAR(16) NOT NULL DEFAULT '',
  store_id   VARCHAR(64) NOT NULL DEFAULT '',
  bind_json  VARCHAR(512) NOT NULL DEFAULT '{}',
  expires_at VARCHAR(40) NOT NULL,
  revoked_at VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_tokens_subject ON auth_tokens(subject_id, prefix);
CREATE TABLE IF NOT EXISTS auth_qr_challenges (
  ticket_hash  VARCHAR(64) PRIMARY KEY,
  scene        VARCHAR(24) NOT NULL,
  end_ref      VARCHAR(64) NOT NULL DEFAULT '',
  state        VARCHAR(16) NOT NULL,
  user_id      VARCHAR(64) NOT NULL DEFAULT '',
  result_token VARCHAR(512) NOT NULL DEFAULT '',
  store_id     VARCHAR(64) NOT NULL DEFAULT '',
  created_at   VARCHAR(40) NOT NULL,
  expires_at   VARCHAR(40) NOT NULL,
  done_at      VARCHAR(40) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS auth_audit (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  at          VARCHAR(40) NOT NULL,
  subject     VARCHAR(64) NOT NULL DEFAULT '',
  role        VARCHAR(16) NOT NULL DEFAULT '',
  action      VARCHAR(64) NOT NULL,
  result      VARCHAR(16) NOT NULL,
  store_id    VARCHAR(64) NOT NULL DEFAULT '',
  machine_id  VARCHAR(64) NOT NULL DEFAULT '',
  ip          VARCHAR(64) NOT NULL DEFAULT '',
  detail_json VARCHAR(1024) NOT NULL DEFAULT '{}'
);
`

type Store struct {
	*db.Store
}

func Open(sqlitePath, mysqlDSN string) (*Store, error) {
	// Upgrade old DB: add the command result column.
	base, err := db.OpenStore(sqlitePath, mysqlDSN, schema, map[string]map[string]string{
		"commands": {"result": "VARCHAR(255) NOT NULL DEFAULT ''"},
	})
	if err != nil {
		return nil, err
	}
	return &Store{Store: base}, nil
}

// SaveEvent stores a client-reported event; a retried event with the same ID is not inserted twice.
func (s *Store) SaveEvent(id, machineID, eventType, payload string) error {
	now := time.Now().Format(time.RFC3339)
	_, err := repo.InsertIgnore(context.Background(), s.DB(), s.Driver(), "events", "id",
		[]string{"id", "machine_id", "type", "payload", "created_at"},
		[]any{id, machineID, eventType, payload, now})
	return err
}

// Events returns recent events (up to 200).
func (s *Store) Events() ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT id, machine_id, type, payload, created_at FROM events ORDER BY created_at DESC, id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, typ, payload, createdAt string
		if err := rows.Scan(&id, &mid, &typ, &payload, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "type": typ, "payload": rawJSON(payload), "created_at": createdAt,
		})
	}
	return out, rows.Err()
}

// CreateCommand creates a remote command.
func (s *Store) CreateCommand(machineID, action, payload string) (map[string]any, error) {
	now := time.Now()
	cmd := map[string]any{
		"id":         fmt.Sprintf("CMD-%d-%s", now.UnixMilli(), machineID),
		"machine_id": machineID,
		"action":     action,
		"payload":    rawJSON(payload),
		"status":     "pending",
		"created_at": now.Format(time.RFC3339),
	}
	_, err := s.DB().Exec(`INSERT INTO commands (id, machine_id, action, payload, status, created_at, acked_at)
		VALUES(?,?,?,?,?,?,'')`,
		cmd["id"], machineID, action, payload, cmd["status"], cmd["created_at"])
	if err != nil {
		return nil, err
	}
	return cmd, nil
}

// PendingCommands returns a seat's pending commands; fetching them marks them sent (delivered at least once).
//
// Semantics: the sent state does not mean the seat received the command, only that it was "delivered to the seat".
// If a seat goes offline before acknowledging, the command stays in sent state. So both pending and sent are returned here
// to guarantee "at-least-once delivery"; final termination is handled by ack (acknowledged) and done/failed (execution result).
// The seat deduplicates by command ID, so redelivery does not cause duplicate execution.
func (s *Store) PendingCommands(machineID string) ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT id, machine_id, action, payload, status, result, created_at
		FROM commands WHERE machine_id=? AND status IN ('pending','sent') ORDER BY created_at LIMIT 20`, machineID)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, payload, st, result, createdAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action,
			"payload": rawJSON(payload), "status": st, "result": result,
			"created_at": createdAt,
		})
	}
	rows.Close()
	for _, c := range out {
		_, _ = s.DB().Exec(`UPDATE commands SET status='sent' WHERE id=?`, c["id"])
	}
	return out, nil
}

// AckCommand marks a command as acknowledged.
func (s *Store) AckCommand(id string) error {
	res, err := s.DB().Exec(`UPDATE commands SET status='acked', acked_at=? WHERE id=?`,
		time.Now().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("指令 %s 不存在", id)
	}
	return nil
}

// CompleteCommand writes back a command's execution result (done / failed).
func (s *Store) CompleteCommand(id, result string, success bool) error {
	status := "done"
	if !success {
		status = "failed"
	}
	if result == "" {
		result = "已执行"
	}
	res, err := s.DB().Exec(`UPDATE commands SET status=?, result=?, acked_at=? WHERE id=?`,
		status, result, time.Now().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("指令 %s 不存在", id)
	}
	return nil
}

// Commands lists commands (optionally filtered by seat, most recent 100, including results).
func (s *Store) Commands(machineID string) ([]map[string]any, error) {
	query := `SELECT id, machine_id, action, payload, status, result, created_at, acked_at FROM commands`
	args := []any{}
	if machineID != "" {
		query += ` WHERE machine_id=?`
		args = append(args, machineID)
	}
	query += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, mid, action, payload, st, result, createdAt, ackedAt string
		if err := rows.Scan(&id, &mid, &action, &payload, &st, &result, &createdAt, &ackedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "machine_id": mid, "action": action, "payload": rawJSON(payload),
			"status": st, "result": result, "created_at": createdAt, "acked_at": ackedAt,
		})
	}
	return out, rows.Err()
}

// CommandByID returns one command and its execution result, or nil when absent.
func (s *Store) CommandByID(id string) (map[string]any, error) {
	if id == "" {
		return nil, nil
	}
	var mid, action, payload, status, result, createdAt, ackedAt string
	err := s.DB().QueryRow(`SELECT machine_id, action, payload, status, result, created_at, acked_at
		FROM commands WHERE id=?`, id).Scan(&mid, &action, &payload, &status, &result, &createdAt, &ackedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": id, "machine_id": mid, "action": action, "payload": rawJSON(payload),
		"status": status, "result": result, "created_at": createdAt, "acked_at": ackedAt,
	}, nil
}

// MarkAlertDispatched records a billing alert push. It returns true only for the
// first delivery of (machine, alert), so dedup survives a portal-ui restart.
func (s *Store) MarkAlertDispatched(machineID, alertID string) (bool, error) {
	return repo.InsertIgnore(context.Background(), s.DB(), s.Driver(), "alert_dispatches",
		"machine_id,alert_id",
		[]string{"machine_id", "alert_id", "created_at"},
		[]any{machineID, alertID, time.Now().Format(time.RFC3339)})
}

// CommandStats returns command counts by status/action and the recent failures,
// for categorized monitoring of remote-command results.
func (s *Store) CommandStats() (map[string]any, error) {
	stats := map[string]any{
		"by_status": map[string]int{}, "by_action": map[string]int{},
		"failed": 0, "total": 0, "recent_failures": []map[string]any{},
	}
	rows, err := s.DB().Query(`SELECT status, COUNT(*) FROM commands GROUP BY status`)
	if err != nil {
		return nil, err
	}
	byStatus := map[string]int{}
	total := 0
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			rows.Close()
			return nil, err
		}
		byStatus[status] = n
		total += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB().Query(`SELECT action, COUNT(*) FROM commands GROUP BY action`)
	if err != nil {
		return nil, err
	}
	byAction := map[string]int{}
	for rows.Next() {
		var action string
		var n int
		if err := rows.Scan(&action, &n); err != nil {
			rows.Close()
			return nil, err
		}
		byAction[action] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB().Query(`SELECT id, machine_id, action, result, created_at FROM commands
		WHERE status='failed' ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	failures := []map[string]any{}
	for rows.Next() {
		var id, mid, action, result, created string
		if err := rows.Scan(&id, &mid, &action, &result, &created); err != nil {
			return nil, err
		}
		failures = append(failures, map[string]any{
			"id": id, "machine_id": mid, "action": action,
			"result": result, "created_at": created,
		})
	}
	stats["by_status"] = byStatus
	stats["by_action"] = byAction
	stats["total"] = total
	stats["failed"] = byStatus["failed"]
	stats["recent_failures"] = failures
	return stats, rows.Err()
}

// GameInfo is an entry in the group game pool (mirrored from the IDC manifest).
type GameInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

// UpsertGames refreshes the game pool used by GroupGamesForSearch. Both dialects
// are supported through the shared upsert helper in netbar-common/db.
func (s *Store) UpsertGames(games []GameInfo) error {
	for _, g := range games {
		if g.ID == "" {
			continue
		}
		err := db.Upsert(s.DB(), s.Driver(), "games", "id", g.ID,
			[]string{"name", "category"}, []any{g.Name, g.Category})
		if err != nil {
			return err
		}
	}
	return nil
}

// GroupGamesForSearch searches the game pool by id, name or category (up to 100 hits).
// An empty query returns the first page of the whole pool.
func (s *Store) GroupGamesForSearch(query string) ([]map[string]any, error) {
	like := "%" + query + "%"
	rows, err := s.DB().Query(`SELECT id, name, category FROM games
		WHERE name LIKE ? OR id LIKE ? OR category LIKE ? ORDER BY name, id LIMIT 100`, like, like, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, category string
		if err := rows.Scan(&id, &name, &category); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "category": category})
	}
	return out, rows.Err()
}

// CreateGroup creates a client-machine group and returns its row.
func (s *Store) CreateGroup(name, diskImage, description string) (map[string]any, error) {
	id := fmt.Sprintf("GRP-%d-%d", time.Now().UnixMilli(), groupSeq.Add(1))
	createdAt := time.Now().Format(time.RFC3339)
	_, err := s.DB().Exec(`INSERT INTO groups (id, name, disk_image, description, created_at)
		VALUES(?,?,?,?,?)`, id, name, diskImage, description, createdAt)
	if err != nil {
		return nil, err
	}
	return groupRow(id, name, diskImage, description, createdAt, 0, 0), nil
}

// EnsureDefaultGroup creates the built-in "all" group (every game + the default
// diskless image) if it is missing, and seeds its game list. It is idempotent:
// an existing group's metadata is left untouched so admin edits are preserved.
func (s *Store) EnsureDefaultGroup(gameIDs []string) error {
	createdAt := time.Now().Format(time.RFC3339)
	var res sql.Result
	var err error
	if s.Driver() == "sqlite" {
		res, err = s.DB().Exec(`INSERT INTO groups (id, name, disk_image, description, created_at)
			VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			allGroupID, "全部游戏", "default", "默认分组，包含全部游戏", createdAt)
	} else {
		res, err = s.DB().Exec(`INSERT IGNORE INTO groups (id, name, disk_image, description, created_at)
			VALUES(?,?,?,?,?)`,
			allGroupID, "全部游戏", "default", "默认分组，包含全部游戏", createdAt)
	}
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil // group already exists: do not overwrite admin edits
	}
	return s.SetGroupGames(allGroupID, gameIDs)
}

// SyncAllGroupGames keeps the "all" group's game list equal to the full game
// pool. The all group is system-managed (semantics: every game), so a full
// refresh here is intentional; manual trimming of its games is not preserved.
func (s *Store) SyncAllGroupGames(gameIDs []string) error {
	var exists int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM groups WHERE id=?`, allGroupID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil // not created yet; EnsureDefaultGroup will create it
	}
	return s.SetGroupGames(allGroupID, gameIDs)
}

// UpdateGroup edits a group's name, diskless image and description.
func (s *Store) UpdateGroup(id, name, diskImage, description string) error {
	res, err := s.DB().Exec(`UPDATE groups SET name=?, disk_image=?, description=? WHERE id=?`,
		name, diskImage, description, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("分组 %s 不存在", id)
	}
	return nil
}

// DeleteGroup removes a group together with its game assignments and members.
// Child rows are deleted in one transaction because foreign-key cascades are not
// guaranteed to be enabled on every deployment.
func (s *Store) DeleteGroup(id string) error {
	return repo.New(s).WithTx(context.Background(), func(tx *sql.Tx) error {
		ctx := context.Background()
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM groups WHERE id=?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("分组 %s 不存在", id)
		}
		if _, err := repo.Delete(ctx, tx, "group_games", "group_id=?", id); err != nil {
			return err
		}
		if _, err := repo.Delete(ctx, tx, "group_members", "group_id=?", id); err != nil {
			return err
		}
		if _, err := repo.Delete(ctx, tx, "groups", "id=?", id); err != nil {
			return err
		}
		return nil
	})
}

// Groups lists all groups with their game and member counts.
func (s *Store) Groups() ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT g.id, g.name, g.disk_image, g.description, g.created_at,
		(SELECT COUNT(*) FROM group_games gg WHERE gg.group_id=g.id),
		(SELECT COUNT(*) FROM group_members gm WHERE gm.group_id=g.id)
		FROM groups g ORDER BY g.created_at, g.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, image, desc, created string
		var gameCount, memberCount int
		if err := rows.Scan(&id, &name, &image, &desc, &created, &gameCount, &memberCount); err != nil {
			return nil, err
		}
		out = append(out, groupRow(id, name, image, desc, created, gameCount, memberCount))
	}
	return out, rows.Err()
}

// Group returns one group with its games (in display order) and member machine IDs.
// It returns (nil, nil) when the group does not exist.
func (s *Store) Group(id string) (map[string]any, error) {
	return s.groupBy(`g.id=?`, id)
}

// MachineGroup returns the group a machine currently belongs to, including its
// games. group_members.machine_id is a primary key, so a machine is in at most
// one group. It returns (nil, nil) when the machine is not in any group.
func (s *Store) MachineGroup(machineID string) (map[string]any, error) {
	if machineID == "" {
		return nil, nil
	}
	return s.groupBy(`gm.machine_id=?`, machineID)
}

// groupBy loads a group using either a group-id or a machine-id predicate, then
// fills in the game and member lists.
func (s *Store) groupBy(predicate string, arg string) (map[string]any, error) {
	row := s.DB().QueryRow(`SELECT g.id, g.name, g.disk_image, g.description, g.created_at,
		(SELECT COUNT(*) FROM group_games gg WHERE gg.group_id=g.id),
		(SELECT COUNT(*) FROM group_members gm WHERE gm.group_id=g.id)
		FROM groups g LEFT JOIN group_members gm ON gm.group_id=g.id WHERE `+predicate, arg)
	var id, name, image, desc, created string
	var gameCount, memberCount int
	if err := row.Scan(&id, &name, &image, &desc, &created, &gameCount, &memberCount); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	out := groupRow(id, name, image, desc, created, gameCount, memberCount)
	games, err := s.groupGames(id)
	if err != nil {
		return nil, err
	}
	members, err := s.groupMembers(id)
	if err != nil {
		return nil, err
	}
	out["games"] = games
	out["members"] = members
	return out, nil
}

func (s *Store) groupGames(groupID string) ([]map[string]any, error) {
	rows, err := s.DB().Query(`SELECT gg.game_id, COALESCE(g.name,''), COALESCE(g.category,''), gg.sort_order
		FROM group_games gg LEFT JOIN games g ON g.id=gg.game_id
		WHERE gg.group_id=? ORDER BY gg.sort_order, gg.game_id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, category string
		var order int
		if err := rows.Scan(&id, &name, &category, &order); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "name": name, "category": category, "sort_order": order,
		})
	}
	return out, rows.Err()
}

func (s *Store) groupMembers(groupID string) ([]string, error) {
	rows, err := s.DB().Query(`SELECT machine_id FROM group_members WHERE group_id=? ORDER BY machine_id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var machineID string
		if err := rows.Scan(&machineID); err != nil {
			return nil, err
		}
		out = append(out, machineID)
	}
	return out, rows.Err()
}

// SetGroupGames replaces a group's game list in the given order (duplicates and
// empty IDs are ignored). The swap is atomic.
func (s *Store) SetGroupGames(groupID string, gameIDs []string) error {
	tx, err := s.DB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM groups WHERE id=?`, groupID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("分组 %s 不存在", groupID)
	}
	if _, err := tx.Exec(`DELETE FROM group_games WHERE group_id=?`, groupID); err != nil {
		return err
	}
	seen := map[string]bool{}
	order := 0
	for _, id := range gameIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if _, err := tx.Exec(`INSERT INTO group_games (group_id, game_id, sort_order) VALUES(?,?,?)`,
			groupID, id, order); err != nil {
			return err
		}
		order++
	}
	return tx.Commit()
}

// JoinGroup moves a machine into a group: the old membership is removed first,
// so the machine_id primary key enforces "one machine, one group".
func (s *Store) JoinGroup(machineID, groupID string) error {
	if machineID == "" || groupID == "" {
		return fmt.Errorf("machine_id 与 group_id 必填")
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM groups WHERE id=?`, groupID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("分组 %s 不存在", groupID)
	}
	if _, err := tx.Exec(`DELETE FROM group_members WHERE machine_id=?`, machineID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO group_members (machine_id, group_id) VALUES(?,?)`,
		machineID, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

// LeaveGroup removes a machine from whichever group it belongs to. It is
// idempotent: leaving a machine that is not in a group is not an error.
func (s *Store) LeaveGroup(machineID string) error {
	_, err := s.DB().Exec(`DELETE FROM group_members WHERE machine_id=?`, machineID)
	return err
}

func groupRow(id, name, image, desc, created string, gameCount, memberCount int) map[string]any {
	return map[string]any{
		"id": id, "name": name, "disk_image": image, "description": desc,
		"created_at": created, "game_count": gameCount, "member_count": memberCount,
	}
}

func rawJSON(s string) any {
	var v any = map[string]any{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return map[string]any{}
	}
	return v
}
