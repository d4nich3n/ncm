package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	Role         string `json:"role"`
	Enabled      bool   `json:"enabled"`
	CreatedAtMS  int64  `json:"created_at_ms"`
	PasswordHash string `json:"-"`
}

var validUsername = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{2,39}$`)

func ValidateUser(username, role string) error {
	if !validUsername.MatchString(username) {
		return fmt.Errorf("%w: username must be 3–40 letters, digits, dots, underscores or hyphens", ErrInvalid)
	}
	if role != "admin" && role != "operator" {
		return fmt.Errorf("%w: invalid role", ErrInvalid)
	}
	return nil
}

const userColumns = "id,username,role,enabled,created_at_ms,password_hash"

func scanUser(row scanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Role, &u.Enabled, &u.CreatedAtMS, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}
func (s *Store) UserByName(ctx context.Context, name string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE username=?", name))
}
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users ORDER BY username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
func (s *Store) AdminCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='admin' AND enabled=1").Scan(&n)
	return n, err
}
func (s *Store) CreateUser(ctx context.Context, name, role, hash string, bootstrap bool) error {
	if err := ValidateUser(name, role); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if bootstrap {
		var n int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n); err != nil {
			return err
		}
		if n != 0 || role != "admin" {
			return fmt.Errorf("%w: bootstrap is only available before the first user is created", ErrConflict)
		}
	}
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE username=?", name).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("%w: username already exists", ErrConflict)
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO users(username,role,password_hash,created_at_ms) VALUES(?,?,?,?)", name, role, hash, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	return tx.Commit()
}

// User updates revoke all existing sessions if role, status or password changes.
func (s *Store) UpdateUser(ctx context.Context, id, actorID int64, role string, enabled bool, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", id))
	if err != nil {
		return err
	}
	if err = ValidateUser(u.Username, role); err != nil {
		return err
	}
	if id == actorID && (role != u.Role || !enabled) {
		return fmt.Errorf("%w: cannot disable or change your own role", ErrConflict)
	}
	if u.Role == "admin" && u.Enabled && (role != "admin" || !enabled) {
		var n int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='admin' AND enabled=1").Scan(&n); err != nil {
			return err
		}
		if n <= 1 {
			return fmt.Errorf("%w: at least one enabled admin is required", ErrConflict)
		}
	}
	if hash == "" {
		hash = u.PasswordHash
	}
	if role == u.Role && enabled == u.Enabled && hash == u.PasswordHash {
		return nil
	}
	if _, err = tx.ExecContext(ctx, "UPDATE users SET role=?,enabled=?,password_hash=? WHERE id=?", role, enabled, hash, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteUser protects the acting account and the last active administrator.
func (s *Store) DeleteUser(ctx context.Context, id, actorID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if id == actorID {
		return fmt.Errorf("%w: cannot delete your own account", ErrConflict)
	}
	actor, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", actorID))
	if err != nil {
		return err
	}
	if !actor.Enabled || actor.Role != "admin" {
		return fmt.Errorf("%w: administrator required", ErrConflict)
	}
	u, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", id))
	if err != nil {
		return err
	}
	if u.Role == "admin" && u.Enabled {
		var n int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='admin' AND enabled=1").Scan(&n); err != nil {
			return err
		}
		if n <= 1 {
			return fmt.Errorf("%w: at least one enabled admin is required", ErrConflict)
		}
	}
	// The sessions FK cascades automatically; audit events retain username text.
	if _, err = tx.ExecContext(ctx, "DELETE FROM users WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// Compare old password hash inside the transaction to avoid racing another reset.
func (s *Store) ChangePassword(ctx context.Context, id int64, oldHash, newHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=? WHERE id=? AND enabled=1 AND password_hash=?", newHash, id, oldHash)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// Admin sessions retain fixed idle and absolute limits. Operator sessions
// have no time-based expiration; account changes and explicit logout revoke them.
const (
	AdminSessionIdle = 30 * time.Minute
	AdminSessionTTL  = 8 * time.Hour
)

func (s *Store) CreateSession(ctx context.Context, token string, u User, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id IN
		(SELECT id FROM users WHERE role='admin' OR role='operator')
        AND (expires_at_ms<>0 OR user_id IN (SELECT id FROM users WHERE role='admin'))
        AND (expires_at_ms<=? OR last_seen_ms<=?)`,
		now.UnixMilli(), now.Add(-AdminSessionIdle).UnixMilli()); err != nil {
		return err
	}
	// Zero denotes no absolute deadline. Validation also checks the current role.
	var expiresAt int64
	if u.Role == "admin" {
		expiresAt = now.Add(AdminSessionTTL).UnixMilli()
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,created_at_ms,last_seen_ms,expires_at_ms)
       SELECT ?,id,?,?,? FROM users WHERE id=? AND enabled=1 AND password_hash=? AND role=?`,
		token, now.UnixMilli(), now.UnixMilli(), expiresAt, u.ID, u.PasswordHash, u.Role)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return tx.Commit()
}
func (s *Store) SessionUser(ctx context.Context, token string, now time.Time) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	u, err := scanUser(tx.QueryRowContext(ctx, `SELECT u.id,u.username,u.role,u.enabled,u.created_at_ms,u.password_hash
      FROM sessions t JOIN users u ON u.id=t.user_id WHERE t.token_hash=? AND u.enabled=1
		AND ((u.role='operator' AND t.expires_at_ms=0) OR
        (u.role IN ('admin','operator') AND t.expires_at_ms>? AND t.last_seen_ms>?))`,
		token, now.UnixMilli(), now.Add(-AdminSessionIdle).UnixMilli()))
	if err != nil {
		return User{}, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE sessions SET last_seen_ms=? WHERE token_hash=? AND last_seen_ms<?", now.UnixMilli(), token, now.Add(-time.Minute).UnixMilli()); err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return u, nil
}
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", token)
	return err
}

type AuditEvent struct {
	ID          int64  `json:"id"`
	TimestampMS int64  `json:"timestamp_ms"`
	Actor       string `json:"actor"`
	Action      string `json:"action"`
	Target      string `json:"target"`
	Outcome     string `json:"outcome"`
	RemoteIP    string `json:"remote_ip"`
}

func (s *Store) RecordAudit(ctx context.Context, e AuditEvent) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(?,?,?,?,?,?)", time.Now().UnixMilli(), e.Actor, e.Action, e.Target, e.Outcome, e.RemoteIP)
	return err
}
func (s *Store) AuditEvents(ctx context.Context, before int64) ([]AuditEvent, error) {
	query := "SELECT id,timestamp_ms,actor,action,target,outcome,remote_ip FROM audit_log WHERE timestamp_ms>=?"
	args := []any{s.auditCutoff(time.Now())}
	if before > 0 {
		query += " AND id<?"
		args = append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY id DESC LIMIT 200", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		if err = rows.Scan(&e.ID, &e.TimestampMS, &e.Actor, &e.Action, &e.Target, &e.Outcome, &e.RemoteIP); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AuditPage uses a fixed ID ceiling until the user refreshes or changes sort.
// This prevents new audit events from shifting the offset of subsequent pages.
type AuditPage struct {
	Rows   []AuditEvent `json:"rows"`
	Anchor int64        `json:"anchor"`
	More   bool         `json:"more"`
}

func (s *Store) SortedAuditEvents(ctx context.Context, key, dir string, offset int, anchor int64) (AuditPage, error) {
	p := AuditPage{Rows: []AuditEvent{}, Anchor: anchor}
	fields := map[string]string{"time": "timestamp_ms", "actor": "actor COLLATE NOCASE", "action": "action COLLATE NOCASE", "target": "target COLLATE NOCASE", "outcome": "outcome COLLATE NOCASE", "ip": "remote_ip COLLATE NOCASE"}
	expr, ok := fields[key]
	if !ok || (dir != "asc" && dir != "desc") || offset < 0 || offset > 10000000 || anchor < 0 {
		return p, ErrInvalid
	}
	if p.Anchor == 0 {
		if err := s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM audit_log").Scan(&p.Anchor); err != nil {
			return p, err
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,timestamp_ms,actor,action,target,outcome,remote_ip FROM audit_log WHERE id<=? AND timestamp_ms>=? ORDER BY "+expr+" "+dir+",id DESC LIMIT 201 OFFSET ?", p.Anchor, s.auditCutoff(time.Now()), offset)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AuditEvent
		if err = rows.Scan(&e.ID, &e.TimestampMS, &e.Actor, &e.Action, &e.Target, &e.Outcome, &e.RemoteIP); err != nil {
			return p, err
		}
		p.Rows = append(p.Rows, e)
	}
	if err = rows.Err(); err != nil {
		return p, err
	}
	if len(p.Rows) > 200 {
		p.More = true
		p.Rows = p.Rows[:200]
	}
	return p, nil
}

func AuditUsername(name string) string {
	name = strings.TrimSpace(name)
	if !validUsername.MatchString(name) {
		return "(invalid username)"
	}
	return name
}
