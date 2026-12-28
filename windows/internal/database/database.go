package database

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed migration_v3.sql
var migrationV3 string

//go:embed migration_v4.sql
var migrationV4 string

//go:embed migration_v5.sql
var migrationV5 string

//go:embed migration_v6.sql
var migrationV6 string

//go:embed migration_v7.sql
var migrationV7 string

//go:embed migration_v8_profiles.sql
var migrationV8Profiles string

//go:embed migration_v8_history.sql
var migrationV8History string

type Monitor struct {
	ID                int64      `json:"id"`
	Name              string     `json:"name"`
	GroupName         string     `json:"group_name"`
	Groups            []GroupRef `json:"groups,omitempty"`
	GroupIDs          []int64    `json:"group_ids,omitempty"`
	Type              string     `json:"type"`
	Host              string     `json:"host"`
	Port              int        `json:"port"`
	IntervalSeconds   int        `json:"interval_seconds"`
	TimeoutSeconds    int        `json:"timeout_seconds"`
	FailureThreshold  int        `json:"failure_threshold"`
	RecoveryThreshold int        `json:"recovery_threshold"`
	SoundName         string     `json:"sound_name"`
	OptionsJSON       string     `json:"options_json"`
	Enabled           bool       `json:"enabled"`
	ArchivedAtMS      *int64     `json:"archived_at_ms,omitempty"`
}

type Incident struct {
	ID        int64
	StartedAt time.Time
	Reason    string
}

type Store struct {
	db          *sql.DB
	historyDays int
	auditDays   int
}

func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	// Create a private DB file if absent without truncating existing data.
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}

	uriPath := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" {
		if strings.HasPrefix(uriPath, "//") {
			return nil, fmt.Errorf("SQLite database must be on a local disk (UNC paths are not supported)")
		}
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &Store{db: db}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate SQLite: %w", err)
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 8 {
		return fmt.Errorf("database schema version %d is newer than supported version 8", version)
	}
	if version == 8 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if version == 0 {
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return err
		}
	}
	if version < 2 {
		if _, err := tx.ExecContext(ctx, "ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'"); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err := tx.ExecContext(ctx, migrationV3); err != nil {
			return err
		}
	}
	if version < 4 {
		if _, err := tx.ExecContext(ctx, migrationV4); err != nil {
			return err
		}
	}
	if version < 5 {
		if _, err := tx.ExecContext(ctx, migrationV5); err != nil {
			return err
		}
	}
	if version < 6 {
		if _, err := tx.ExecContext(ctx, migrationV6); err != nil {
			return err
		}
	}
	if version < 7 {
		if _, err := tx.ExecContext(ctx, migrationV7); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, migrationV8Profiles); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, migrationV8History); err != nil {
		return err
	}
	// Migration must not leave broken references.
	var violations int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&violations); err != nil {
		return err
	}
	if violations != 0 {
		return fmt.Errorf("migration left %d foreign key violations", violations)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 8"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) ListEnabled(ctx context.Context) ([]Monitor, error) {
	return s.listMonitors(ctx, " WHERE enabled=1 AND archived_at_ms IS NULL")
}

func (s *Store) OpenIncident(ctx context.Context, monitorID int64) (*Incident, error) {
	var incident Incident
	var startedMS int64
	err := s.db.QueryRowContext(ctx, `SELECT id, started_at_ms, reason FROM incidents
		WHERE monitor_id = ? AND recovered_at_ms IS NULL AND closed_at_ms IS NULL`, monitorID).
		Scan(&incident.ID, &startedMS, &incident.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	incident.StartedAt = time.UnixMilli(startedMS).UTC()
	return &incident, nil
}

func (s *Store) StartIncident(ctx context.Context, monitorID int64, started time.Time, reason string) (*Incident, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// A unique partial index prevents duplicates if an incident already exists.
	_, err = tx.ExecContext(ctx, `INSERT INTO incidents(monitor_id, started_at_ms, reason, monitor_name, monitor_group, monitor_type, monitor_host, monitor_port, monitor_groups_json)
		SELECT id, ?, ?, name, group_name, type, host, port, `+groupJSON+` FROM monitors
		WHERE id=? AND enabled=1 AND archived_at_ms IS NULL
		ON CONFLICT(monitor_id) WHERE recovered_at_ms IS NULL AND closed_at_ms IS NULL DO NOTHING`,
		started.UnixMilli(), reason, monitorID)
	if err != nil {
		return nil, err
	}
	var i Incident
	var startedMS int64
	err = tx.QueryRowContext(ctx, `SELECT id, started_at_ms, reason FROM incidents
		WHERE monitor_id = ? AND recovered_at_ms IS NULL AND closed_at_ms IS NULL`, monitorID).
		Scan(&i.ID, &startedMS, &i.Reason)
	if err != nil {
		return nil, err
	}
	i.StartedAt = time.UnixMilli(startedMS).UTC()
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &i, nil
}

func (s *Store) RecoverIncident(ctx context.Context, id int64, recovered time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE incidents
		SET recovered_at_ms = MAX(started_at_ms, ?) WHERE id = ? AND recovered_at_ms IS NULL AND closed_at_ms IS NULL`,
		recovered.UnixMilli(), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	// A retry after a committed recovery is safe, but a missing row is not.
	var closed int
	if err := s.db.QueryRowContext(ctx, `SELECT recovered_at_ms IS NOT NULL FROM incidents WHERE id = ?`, id).Scan(&closed); err != nil {
		return err
	}
	if closed != 1 {
		return fmt.Errorf("could not recover incident %d", id)
	}
	return nil
}
