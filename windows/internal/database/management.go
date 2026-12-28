package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid configuration")
)

const monitorColumns = "id,name,group_name,type,host,port,interval_seconds,timeout_seconds,failure_threshold,recovery_threshold,sound_name,options_json,enabled,archived_at_ms"

const monitorSelect = monitorColumns + "," + groupJSON

type scanner interface{ Scan(...any) error }

func scanMonitor(row scanner) (Monitor, error) {
	var m Monitor
	var archived sql.NullInt64
	var groupData string
	err := row.Scan(&m.ID, &m.Name, &m.GroupName, &m.Type, &m.Host, &m.Port, &m.IntervalSeconds, &m.TimeoutSeconds,
		&m.FailureThreshold, &m.RecoveryThreshold, &m.SoundName, &m.OptionsJSON, &m.Enabled, &archived, &groupData)
	if archived.Valid {
		m.ArchivedAtMS = &archived.Int64
	}
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal([]byte(groupData), &m.Groups)
	}
	return m, err
}

func (s *Store) listMonitors(ctx context.Context, suffix string) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+monitorSelect+" FROM monitors"+suffix+" ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Monitor{}
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (s *Store) ListMonitors(ctx context.Context) ([]Monitor, error) { return s.listMonitors(ctx, "") }

func (s *Store) GetMonitor(ctx context.Context, id int64) (Monitor, error) {
	return scanMonitor(s.db.QueryRowContext(ctx, "SELECT "+monitorSelect+" FROM monitors WHERE id=?", id))
}

func ValidName(name string, max int) bool {
	if name == "" || name != strings.TrimSpace(name) || utf8.RuneCountInString(name) > max {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func ValidateMonitor(m Monitor) error {
	if !ValidName(m.Name, 120) || (m.GroupIDs == nil && !ValidName(m.GroupName, 100)) {
		return fmt.Errorf("%w: monitor name (1–120) and group (1–100) required", ErrInvalid)
	}
	if len(m.Host) > 2048 || m.Host == "" || m.Host != strings.TrimSpace(m.Host) {
		return fmt.Errorf("%w: target is required, max 2048 bytes", ErrInvalid)
	}
	if !ValidName(m.SoundName, 80) {
		return fmt.Errorf("%w: invalid sound name", ErrInvalid)
	}
	if m.Port < 0 || m.Port > 65535 || m.IntervalSeconds < 1 || m.IntervalSeconds > 86400 ||
		m.TimeoutSeconds < 1 || m.TimeoutSeconds > 300 || m.FailureThreshold < 1 || m.FailureThreshold > 100 ||
		m.RecoveryThreshold < 1 || m.RecoveryThreshold > 100 {
		return fmt.Errorf("%w: check interval 1..86400, timeout 1..300, thresholds 1..100, port 0..65535", ErrInvalid)
	}
	return nil
}

func sqliteError(err error) error {
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
		if se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || se.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
			return fmt.Errorf("%w: name already exists", ErrConflict)
		}
		return fmt.Errorf("%w: database constraint rejected the change", ErrInvalid)
	}
	return err
}

func groupExists(ctx context.Context, tx *sql.Tx, name string) error {
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM monitor_groups WHERE name=?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: group does not exist", ErrInvalid)
	}
	return err
}

func (s *Store) CreateMonitor(ctx context.Context, m Monitor) (int64, error) {
	if err := ValidateMonitor(m); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ids, err := resolveGroups(ctx, tx, &m)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO monitors(name,group_name,type,host,port,interval_seconds,timeout_seconds,
		failure_threshold,recovery_threshold,sound_name,options_json,enabled) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.Name, m.GroupName, m.Type, m.Host, m.Port, m.IntervalSeconds, m.TimeoutSeconds, m.FailureThreshold, m.RecoveryThreshold, m.SoundName, m.OptionsJSON, m.Enabled)
	if err != nil {
		return 0, sqliteError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := replaceMembership(ctx, tx, id, ids); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func optionsEqual(a, b string) bool {
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return a == b
	}
	return reflect.DeepEqual(x, y)
}

func closeIncident(ctx context.Context, tx *sql.Tx, id int64, reason string) error {
	_, err := tx.ExecContext(ctx, `UPDATE incidents SET closed_at_ms=MAX(started_at_ms,?),closure_reason=?
		WHERE monitor_id=? AND recovered_at_ms IS NULL AND closed_at_ms IS NULL`, time.Now().UTC().UnixMilli(), reason, id)
	return err
}

func (s *Store) UpdateMonitor(ctx context.Context, id int64, m Monitor) error {
	if err := ValidateMonitor(m); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := scanMonitor(tx.QueryRowContext(ctx, "SELECT "+monitorSelect+" FROM monitors WHERE id=?", id))
	if err != nil {
		return err
	}
	if old.ArchivedAtMS != nil {
		return fmt.Errorf("%w: restore archived monitor first", ErrConflict)
	}
	ids, err := resolveGroups(ctx, tx, &m)
	if err != nil {
		return err
	}
	reason := ""
	if old.Enabled && !m.Enabled {
		reason = "monitor_disabled"
	} else if old.Type != m.Type || old.Host != m.Host || old.Port != m.Port || !optionsEqual(old.OptionsJSON, m.OptionsJSON) {
		reason = "configuration_changed"
	}
	if reason != "" {
		if err := closeIncident(ctx, tx, id, reason); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE monitors SET name=?,group_name=?,type=?,host=?,port=?,interval_seconds=?,timeout_seconds=?,
		failure_threshold=?,recovery_threshold=?,sound_name=?,options_json=?,enabled=? WHERE id=?`,
		m.Name, m.GroupName, m.Type, m.Host, m.Port, m.IntervalSeconds, m.TimeoutSeconds, m.FailureThreshold, m.RecoveryThreshold, m.SoundName, m.OptionsJSON, m.Enabled, id)
	if err != nil {
		return sqliteError(err)
	}
	if err := replaceMembership(ctx, tx, id, ids); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetEnabled(ctx context.Context, id int64, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, err := scanMonitor(tx.QueryRowContext(ctx, "SELECT "+monitorSelect+" FROM monitors WHERE id=?", id))
	if err != nil {
		return err
	}
	if m.ArchivedAtMS != nil {
		return fmt.Errorf("%w: restore archived monitor first", ErrConflict)
	}
	if !enabled {
		if err := closeIncident(ctx, tx, id, "monitor_disabled"); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE monitors SET enabled=? WHERE id=?", enabled, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ArchiveMonitor(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, err := scanMonitor(tx.QueryRowContext(ctx, "SELECT "+monitorSelect+" FROM monitors WHERE id=?", id))
	if err != nil {
		return err
	}
	if m.ArchivedAtMS != nil {
		return nil
	}
	if err := closeIncident(ctx, tx, id, "monitor_archived"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE monitors SET enabled=0,archived_at_ms=? WHERE id=?", time.Now().UTC().UnixMilli(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteMonitor removes configuration, not its historical identity or events.
func (s *Store) DeleteMonitor(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = scanMonitor(tx.QueryRowContext(ctx, "SELECT "+monitorSelect+" FROM monitors WHERE id=?", id)); err != nil {
		return err
	}
	if err = closeIncident(ctx, tx, id, "monitor_deleted"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM monitors WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) RestoreMonitor(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "UPDATE monitors SET archived_at_ms=NULL,enabled=0 WHERE id=? AND archived_at_ms IS NOT NULL", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: monitor is not archived", ErrConflict)
	}
	return nil
}

type Group struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ParentID   *int64 `json:"parent_id"`
	ParentName string `json:"parent_name,omitempty"`
	Label      string `json:"label"`
	Enabled    int    `json:"enabled_count"`
	Disabled   int    `json:"disabled_count"`
	Archived   int    `json:"archived_count"`
}

func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT g.id,g.name,g.parent_id,COALESCE(p.name,''),
		SUM(CASE WHEN m.id IS NOT NULL AND m.archived_at_ms IS NULL AND m.enabled=1 THEN 1 ELSE 0 END),
		SUM(CASE WHEN m.id IS NOT NULL AND m.archived_at_ms IS NULL AND m.enabled=0 THEN 1 ELSE 0 END),
		SUM(CASE WHEN m.archived_at_ms IS NOT NULL THEN 1 ELSE 0 END)
		FROM monitor_groups g LEFT JOIN monitor_groups p ON p.id=g.parent_id LEFT JOIN monitors m ON m.id IN (SELECT mm.monitor_id FROM monitor_group_members mm JOIN monitor_groups member ON member.id=mm.group_id WHERE member.id=g.id OR member.parent_id=g.id) GROUP BY g.id,g.name,g.parent_id,p.name ORDER BY g.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name, &g.ParentID, &g.ParentName, &g.Enabled, &g.Disabled, &g.Archived); err != nil {
			return nil, err
		}
		g.Label = g.Name
		if g.ParentID != nil {
			g.Label = strings.TrimPrefix(g.Name, g.ParentName+" / ")
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (s *Store) CreateGroup(ctx context.Context, name string) error {
	return s.CreateChildGroup(ctx, name, nil)
}
func (s *Store) CreateChildGroup(ctx context.Context, label string, parentID *int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	name, err := groupPath(ctx, tx, label, parentID)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO monitor_groups(name,parent_id) VALUES(?,?)", name, parentID); err != nil {
		return sqliteError(err)
	}
	return tx.Commit()
}
func (s *Store) RenameGroup(ctx context.Context, id int64, label string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	var parentID *int64
	err = tx.QueryRowContext(ctx, "SELECT name,parent_id FROM monitor_groups WHERE id=?", id).Scan(&old, &parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == "Default" {
		return fmt.Errorf("%w: Default group is reserved", ErrConflict)
	}
	name, err := groupPath(ctx, tx, label, parentID)
	if err != nil {
		return err
	}
	if old == name {
		return nil
	}
	if _, err = tx.ExecContext(ctx, "UPDATE monitor_groups SET name=? WHERE id=?", name, id); err != nil {
		return sqliteError(err)
	}
	// Each child retains its ID and its local label.
	if parentID == nil {
		rows, err := tx.QueryContext(ctx, "SELECT id,name FROM monitor_groups WHERE parent_id=?", id)
		if err != nil {
			return err
		}
		type child struct {
			id   int64
			name string
		}
		var children []child
		for rows.Next() {
			var c child
			if err = rows.Scan(&c.id, &c.name); err != nil {
				rows.Close()
				return err
			}
			children = append(children, c)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, c := range children {
			path := name + " / " + strings.TrimPrefix(c.name, old+" / ")
			if !ValidName(path, 100) {
				return fmt.Errorf("%w: child path exceeds 100 characters", ErrInvalid)
			}
			if _, err = tx.ExecContext(ctx, "UPDATE monitor_groups SET name=? WHERE id=?", path, c.id); err != nil {
				return sqliteError(err)
			}
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, "SELECT name FROM monitor_groups WHERE id=?", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if name == "Default" {
		return fmt.Errorf("%w: Default group is reserved", ErrConflict)
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM monitor_group_members WHERE group_id=?)+(SELECT COUNT(*) FROM monitor_groups WHERE parent_id=?)", id, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: group has assigned monitors (including archived) or child groups", ErrConflict)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM monitor_groups WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}
