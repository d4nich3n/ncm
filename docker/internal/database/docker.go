package database

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/mattn/go-sqlite3"
)

//go:embed docker_profiles.sql
var dockerProfilesSQL string

//go:embed docker_runtime.sql
var dockerRuntimeSQL string

const dockerApplicationID = 1313033540

// Each connection has its own attached in-memory runtime. All application SQL
// uses unique unqualified table names, so there is no disk fallback.
func init() {
	sql.Register("sqlite3-ncm-docker", &sqlite3.SQLiteDriver{
		ConnectHook: func(conn *sqlite3.SQLiteConn) error {
			_, err := conn.Exec(dockerRuntimeSQL, nil)
			return err
		},
	})
}

func profileDSN(abs string) string {
	u := url.URL{Scheme: "file", Path: abs}
	q := u.Query()
	q.Set("_busy_timeout", "5000")
	q.Set("_foreign_keys", "on")
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", "FULL")
	q.Set("_temp_store", "MEMORY")
	u.RawQuery = q.Encode()
	return u.String()
}

// OpenDocker opens a durable profile database and a completely in-memory
// runtime schema. It never opens a standard NCM database as a profile database.
func OpenDocker(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	// flock is on a separate inode; the lock is released automatically if the
	// process crashes. One instance/replica per local profile directory.
	lock, err := os.OpenFile(abs+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("profile database already in use (single instance only): %w", err)
	}
	var once sync.Once
	release := func() { once.Do(func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); _ = lock.Close() }) }
	ok := false
	defer func() {
		if !ok {
			release()
		}
	}()
	// Reject non-Docker databases before changing journal mode or other metadata.
	if info, e := os.Lstat(abs); e == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("profile database must be a regular local file")
		}
		if info.Size() > 0 {
			u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro&_busy_timeout=5000"}
			ro, e := sql.Open("sqlite3", u.String())
			if e != nil {
				return nil, e
			}
			var app, version int
			e = ro.QueryRowContext(ctx, "PRAGMA application_id").Scan(&app)
			if e == nil {
				e = ro.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
			}
			ro.Close()
			if e != nil {
				return nil, fmt.Errorf("read profile database: %w", e)
			}
			if app != dockerApplicationID || (version != 7 && version != 8) {
				return nil, fmt.Errorf("not an NCM Docker profile database (application_id=%d, schema=%d); use -import-profiles with an offline schema-7/8 backup", app, version)
			}
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	dsn := profileDSN(abs)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	err = func() error {
		var app, version int
		if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&app); err != nil {
			return err
		}
		if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if app == 0 && version == 0 {
			var n int
			if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'").Scan(&n); e != nil {
				return e
			}
			if n != 0 {
				return fmt.Errorf("refusing to initialize nonempty database")
			}
			tx, e := db.BeginTx(ctx, nil)
			if e != nil {
				return e
			}
			defer tx.Rollback()
			if _, e = tx.ExecContext(ctx, dockerProfilesSQL); e != nil {
				return e
			}
			if e = tx.Commit(); e != nil {
				return e
			}
			version = 7
		} else if app != dockerApplicationID || (version != 7 && version != 8) {
			return fmt.Errorf("invalid Docker profile schema")
		}
		if version == 7 {
			tx, e := db.BeginTx(ctx, nil)
			if e != nil {
				return e
			}
			defer tx.Rollback()
			if _, e = tx.ExecContext(ctx, migrationV8Profiles); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "PRAGMA user_version=8"); e != nil {
				return e
			}
			if e = tx.Commit(); e != nil {
				return e
			}
		}
		// Fail closed if there is a runtime table or any unexpected table in main.
		var n int
		if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.sqlite_master WHERE type='table' AND name NOT IN ('monitors','monitor_groups','monitor_identities','sounds','users','sqlite_sequence','monitor_group_members')").Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return fmt.Errorf("unexpected persistent table; refusing startup")
		}
		if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.sqlite_master WHERE type='table' AND name IN ('monitors','monitor_groups','monitor_identities','sounds','users','sqlite_sequence','monitor_group_members')").Scan(&n); e != nil {
			return e
		}
		if n != 7 {
			return fmt.Errorf("incomplete Docker profile schema")
		}
		if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.sqlite_master WHERE name='connectivity_events'").Scan(&n); e != nil || n != 0 {
			return fmt.Errorf("unexpected persistent history view: %v", e)
		}
		return nil
	}()
	closeErr := db.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	db, err = sql.Open("sqlite3-ncm-docker", dsn)
	if err != nil {
		return nil, err
	}
	// A stable physical SQLite connection is required for the memory schema.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	ok = true
	return &Store{db: db, closeFn: release}, nil
}

// ImportDockerProfiles imports ONLY configuration records from an existing
// schema-7/8 backup, in one transaction. It refuses a non-pristine destination.
func (s *Store) ImportDockerProfiles(ctx context.Context, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source backup must be a file")
	}
	// Source is an offline, self-contained SQLite backup. Immutable mode
	// avoids creating WAL/SHM files beside a read-only bind mount.
	for _, suffix := range []string{"-wal", "-journal"} {
		if side, e := os.Stat(abs + suffix); e == nil && side.Size() > 0 {
			return fmt.Errorf("source has a journal; create a self-contained SQLite .backup first")
		}
	}
	src := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro&immutable=1"}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "ATTACH DATABASE ? AS importsrc", src.String()); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "DETACH DATABASE importsrc")
	var app, version int
	var integrity string
	if err = conn.QueryRowContext(ctx, "PRAGMA importsrc.application_id").Scan(&app); err != nil {
		return err
	}
	if err = conn.QueryRowContext(ctx, "PRAGMA importsrc.user_version").Scan(&version); err != nil {
		return err
	}
	if (version != 7 && version != 8) || app != 0 {
		return fmt.Errorf("source must be a standard NCM schema-7/8 SQLite backup")
	}
	if err = conn.QueryRowContext(ctx, "PRAGMA importsrc.integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return fmt.Errorf("source integrity check failed: %s %v", integrity, err)
	}
	var n int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_foreign_key_check(NULL,'importsrc')").Scan(&n); err != nil || n != 0 {
		return fmt.Errorf("source foreign key check failed: %d %v", n, err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM main.monitors)+(SELECT COUNT(*) FROM main.users)+(SELECT COUNT(*) FROM main.monitor_identities)+(SELECT COUNT(*) FROM main.monitor_groups WHERE name<>'Default')+(SELECT COUNT(*) FROM main.sounds WHERE builtin=0)`).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("destination is not empty; import requires a fresh profile database")
	}
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM importsrc.monitor_groups g JOIN main.monitor_groups d ON g.id=d.id AND g.name=d.name WHERE g.name='Default'").Scan(&n); err != nil || n != 1 {
		return fmt.Errorf("source Default group metadata is incompatible")
	}
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM importsrc.sounds s JOIN main.sounds d ON s.id=d.id AND s.sound_key=d.sound_key WHERE s.builtin=1 AND d.builtin=1").Scan(&n); err != nil || n != 2 {
		return fmt.Errorf("source built-in sound metadata is incompatible")
	}
	statements := []string{
		"INSERT INTO main.monitor_groups(id,name) SELECT id,name FROM importsrc.monitor_groups WHERE name<>'Default'",
		"INSERT INTO main.sounds(id,sound_key,name,filename,mime,data,builtin,updated_at_ms) SELECT id,sound_key,name,filename,mime,data,builtin,updated_at_ms FROM importsrc.sounds WHERE builtin=0",
		"INSERT INTO main.monitors(" + monitorColumns + ") SELECT " + monitorColumns + " FROM importsrc.monitors",
		"INSERT OR IGNORE INTO main.monitor_identities(id) SELECT id FROM importsrc.monitor_identities",
		"INSERT INTO main.users(id,username,role,enabled,created_at_ms,password_hash) SELECT id,username,role,enabled,created_at_ms,password_hash FROM importsrc.users",
		"INSERT INTO main.sqlite_sequence(name,seq) SELECT name,seq FROM importsrc.sqlite_sequence AS src WHERE name IN ('monitors','monitor_groups','users') AND NOT EXISTS(SELECT 1 FROM main.sqlite_sequence AS dst WHERE dst.name=src.name)",
		"UPDATE main.sqlite_sequence SET seq=MAX(seq,COALESCE((SELECT src.seq FROM importsrc.sqlite_sequence AS src WHERE src.name=main.sqlite_sequence.name),0)) WHERE name IN ('monitors','monitor_groups','users')",
	}
	if version == 8 {
		statements[0] = "INSERT INTO main.monitor_groups(id,name,parent_id) SELECT id,name,parent_id FROM importsrc.monitor_groups WHERE name<>'Default' AND parent_id IS NULL"
		statements = append(statements[:1], append([]string{"INSERT INTO main.monitor_groups(id,name,parent_id) SELECT id,name,parent_id FROM importsrc.monitor_groups WHERE parent_id IS NOT NULL"}, statements[1:]...)...)
		statements = append(statements, "INSERT OR IGNORE INTO main.monitor_group_members(monitor_id,group_id) SELECT monitor_id,group_id FROM importsrc.monitor_group_members")
	}
	for _, q := range statements {
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("profile import: %w", err)
		}
	}
	return tx.Commit()
}
