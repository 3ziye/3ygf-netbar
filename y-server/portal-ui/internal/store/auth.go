package store

import (
	"database/sql"
	"time"
)

// ===== Grants: the single authorization table (user × store × role) =====

type Grant struct {
	UserID    string `json:"user_id"`
	StoreID   string `json:"store_id"`
	Role      string `json:"role"`
	Account   string `json:"account"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// UpsertGrant inserts or updates one (user, store) grant.
func (s *Store) UpsertGrant(g Grant) error {
	now := time.Now().Format(time.RFC3339)
	if g.CreatedAt == "" {
		g.CreatedAt = now
	}
	g.UpdatedAt = now
	return dbUpsert(s.DB(), s.Driver(), "auth_grants", "user_id,store_id",
		[]string{"user_id", "store_id"}, []any{g.UserID, g.StoreID},
		[]string{"role", "account", "created_at", "updated_at"},
		[]any{g.Role, g.Account, g.CreatedAt, g.UpdatedAt})
}

// DeleteGrant removes a user's grant in one store.
func (s *Store) DeleteGrant(userID, storeID string) error {
	_, err := s.DB().Exec(`DELETE FROM auth_grants WHERE user_id=? AND store_id=?`, userID, storeID)
	return err
}

// Grant returns one (user, store) grant, or nil when absent.
func (s *Store) Grant(userID, storeID string) (*Grant, error) {
	var g Grant
	err := s.DB().QueryRow(`SELECT user_id,store_id,role,account,created_at,updated_at
		FROM auth_grants WHERE user_id=? AND store_id=?`, userID, storeID).
		Scan(&g.UserID, &g.StoreID, &g.Role, &g.Account, &g.CreatedAt, &g.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// Grants returns all grants, optionally filtered by user.
func (s *Store) Grants(userID string) ([]Grant, error) {
	q := `SELECT user_id,store_id,role,account,created_at,updated_at FROM auth_grants`
	args := []any{}
	if userID != "" {
		q += ` WHERE user_id=?`
		args = append(args, userID)
	}
	q += ` ORDER BY user_id,store_id`
	rows, err := s.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.UserID, &g.StoreID, &g.Role, &g.Account, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ===== End credentials =====

type End struct {
	EndID      string `json:"end_id"`
	Kind       string `json:"kind"`
	SecretHash string `json:"secret_hash"`
	Enabled    bool   `json:"enabled"`
	CreatedAt  string `json:"created_at"`
	RotatedAt  string `json:"rotated_at"`
}

func (s *Store) UpsertEnd(e End) error {
	now := time.Now().Format(time.RFC3339)
	if e.CreatedAt == "" {
		e.CreatedAt = now
	}
	enabled := 0
	if e.Enabled {
		enabled = 1
	}
	return dbUpsert(s.DB(), s.Driver(), "auth_ends", "end_id", []string{"end_id"}, []any{e.EndID},
		[]string{"kind", "secret_hash", "enabled", "created_at", "rotated_at"},
		[]any{e.Kind, e.SecretHash, enabled, e.CreatedAt, e.RotatedAt})
}

func (s *Store) End(endID string) (*End, error) {
	var e End
	var enabled int
	err := s.DB().QueryRow(`SELECT end_id,kind,secret_hash,enabled,created_at,rotated_at FROM auth_ends WHERE end_id=?`, endID).
		Scan(&e.EndID, &e.Kind, &e.SecretHash, &enabled, &e.CreatedAt, &e.RotatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Enabled = enabled == 1
	return &e, nil
}

func (s *Store) Ends() ([]End, error) {
	rows, err := s.DB().Query(`SELECT end_id,kind,secret_hash,enabled,created_at,rotated_at FROM auth_ends ORDER BY kind,end_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []End{}
	for rows.Next() {
		var e End
		var enabled int
		if err := rows.Scan(&e.EndID, &e.Kind, &e.SecretHash, &enabled, &e.CreatedAt, &e.RotatedAt); err != nil {
			return nil, err
		}
		e.Enabled = enabled == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

// ===== Passwords (staff and customers both local) =====

func (s *Store) SetPassword(userID, hash string, mustChange bool) error {
	mc := 0
	if mustChange {
		mc = 1
	}
	return dbUpsert(s.DB(), s.Driver(), "auth_passwords", "user_id", []string{"user_id"}, []any{userID},
		[]string{"password_hash", "must_change", "updated_at"},
		[]any{hash, mc, time.Now().Format(time.RFC3339)})
}

func (s *Store) Password(userID string) (hash string, mustChange bool, err error) {
	var mc int
	err = s.DB().QueryRow(`SELECT password_hash,must_change FROM auth_passwords WHERE user_id=?`, userID).
		Scan(&hash, &mc)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return hash, mc == 1, err
}

// ===== Tokens (only SHA-256 hashes are stored) =====

type TokenRecord struct {
	Hash      string
	Prefix    string
	SubjectID string
	Role      string
	StoreID   string
	BindJSON  string
	ExpiresAt time.Time
	RevokedAt string
}

func (s *Store) SaveToken(t TokenRecord) error {
	_, err := s.DB().Exec(`INSERT INTO auth_tokens(token_hash,prefix,subject_id,role,store_id,bind_json,expires_at,revoked_at)
		VALUES(?,?,?,?,?,?,?,'')`, t.Hash, t.Prefix, t.SubjectID, t.Role, t.StoreID, t.BindJSON, t.ExpiresAt.Format(time.RFC3339))
	return err
}

func (s *Store) Token(hash string) (*TokenRecord, error) {
	var t TokenRecord
	var exp string
	err := s.DB().QueryRow(`SELECT token_hash,prefix,subject_id,role,store_id,bind_json,expires_at,revoked_at
		FROM auth_tokens WHERE token_hash=?`, hash).
		Scan(&t.Hash, &t.Prefix, &t.SubjectID, &t.Role, &t.StoreID, &t.BindJSON, &exp, &t.RevokedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if exp != "" {
		t.ExpiresAt, _ = time.Parse(time.RFC3339, exp)
	}
	return &t, nil
}

func (s *Store) RevokeToken(hash string) error {
	_, err := s.DB().Exec(`UPDATE auth_tokens SET revoked_at=? WHERE token_hash=? AND revoked_at=''`,
		time.Now().Format(time.RFC3339), hash)
	return err
}

// RevokeUserTokens revokes all user tokens for a (user, store) on role change/leave.
func (s *Store) RevokeUserTokens(userID, storeID string) error {
	_, err := s.DB().Exec(`UPDATE auth_tokens SET revoked_at=? WHERE subject_id=? AND store_id=? AND prefix='nbp_u_' AND revoked_at=''`,
		time.Now().Format(time.RFC3339), userID, storeID)
	return err
}

// ===== QR challenges (four scenes share one state machine) =====

type QRChallenge struct {
	TicketHash  string
	Scene       string
	EndRef      string
	State       string
	UserID      string
	ResultToken string
	StoreID     string
	CreatedAt   string
	ExpiresAt   string
	DoneAt      string
}

func (s *Store) SaveQR(c QRChallenge) error {
	_, err := s.DB().Exec(`INSERT INTO auth_qr_challenges(ticket_hash,scene,end_ref,state,user_id,result_token,store_id,created_at,expires_at,done_at)
		VALUES(?,?,?,?,?,?,?,?,?,'')`, c.TicketHash, c.Scene, c.EndRef, c.State, c.UserID, c.ResultToken, c.StoreID, c.CreatedAt, c.ExpiresAt)
	return err
}

func (s *Store) QR(ticketHash string) (*QRChallenge, error) {
	var c QRChallenge
	err := s.DB().QueryRow(`SELECT ticket_hash,scene,end_ref,state,user_id,result_token,store_id,created_at,expires_at,done_at
		FROM auth_qr_challenges WHERE ticket_hash=?`, ticketHash).
		Scan(&c.TicketHash, &c.Scene, &c.EndRef, &c.State, &c.UserID, &c.ResultToken, &c.StoreID, &c.CreatedAt, &c.ExpiresAt, &c.DoneAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ExpireActiveQR marks any active ticket for a given end_ref as cancelled, so
// a screen shows only one live QR at a time.
func (s *Store) ExpireActiveQR(endRef string) error {
	_, err := s.DB().Exec(`UPDATE auth_qr_challenges SET state='cancelled', done_at=?
		WHERE end_ref=? AND state IN ('pending','approved')`, time.Now().Format(time.RFC3339), endRef)
	return err
}

func (s *Store) UpdateQR(c QRChallenge) error {
	_, err := s.DB().Exec(`UPDATE auth_qr_challenges SET state=?,user_id=?,result_token=?,done_at=? WHERE ticket_hash=?`,
		c.State, c.UserID, c.ResultToken, c.DoneAt, c.TicketHash)
	return err
}

// ===== Audit =====

func (s *Store) Audit(subject, role, action, result, storeID, machineID, ip, detail string) {
	_, _ = s.DB().Exec(`INSERT INTO auth_audit(at,subject,role,action,result,store_id,machine_id,ip,detail_json)
		VALUES(?,?,?,?,?,?,?,?,?)`, time.Now().Format(time.RFC3339), subject, role, action, result, storeID, machineID, ip, detail)
}

// ===== helpers =====

// dbUpsert uses the dialect-appropriate upsert for small auth tables.
func dbUpsert(d *sql.DB, driver, table, pkCols string, pkKeys []string, pkVals []any, setCols []string, setVals []any) error {
	cols := append(append([]string{}, pkKeys...), setCols...)
	vals := append(append([]any{}, pkVals...), setVals...)
	ph := make([]string, len(cols))
	for i := range cols {
		ph[i] = "?"
	}
	if driver == "sqlite" {
		update := make([]string, len(setCols))
		for i, c := range setCols {
			update[i] = c + "=excluded." + c
		}
		_, err := d.Exec(`INSERT INTO `+table+` (`+joinComma(cols)+`) VALUES(`+joinComma(ph)+`)
			ON CONFLICT(`+pkCols+`) DO UPDATE SET `+joinComma(update), vals...)
		return err
	}
	update := make([]string, len(setCols))
	for i, c := range setCols {
		update[i] = c + "=VALUES(" + c + ")"
	}
	_, err := d.Exec(`INSERT INTO `+table+` (`+joinComma(cols)+`) VALUES(`+joinComma(ph)+`)
		ON DUPLICATE KEY UPDATE `+joinComma(update), vals...)
	return err
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ","
		}
		out += p
	}
	return out
}
