package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestIncidentLifecycle(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "data", "ncm.db")
	s, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.ExecContext(ctx, `INSERT INTO monitors(name, host, port) VALUES ('test', '127.0.0.1', 8080)`); err != nil {
		t.Fatal(err)
	}
	monitors, err := s.ListEnabled(ctx)
	if err != nil || len(monitors) != 1 {
		t.Fatalf("monitor load: %v / %v", monitors, err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	id := monitors[0].ID
	i, err := s.StartIncident(ctx, id, now, "timeout")
	if err != nil {
		t.Fatal(err)
	}
	dup, err := s.StartIncident(ctx, id, now.Add(time.Second), "repeat")
	if err != nil || dup == nil || dup.ID != i.ID || dup.Reason != i.Reason {
		t.Fatalf("unexpected duplicate: %v / %v", dup, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	open, err := s.OpenIncident(ctx, id)
	if err != nil || open == nil || open.ID != i.ID || !open.StartedAt.Equal(now) {
		t.Fatalf("restart failed: %v / %v", open, err)
	}
	if err := s.RecoverIncident(ctx, i.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecoverIncident(ctx, i.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	open, err = s.OpenIncident(ctx, id)
	if err != nil || open != nil {
		t.Fatalf("incident still open: %v / %v", open, err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM incidents").Scan(&count); err != nil || count != 1 {
		t.Fatalf("history: %d / %v", count, err)
	}
}

func TestMigrateStep02(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite3", p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, schema); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, "PRAGMA user_version=1; INSERT INTO monitors(name,host,port) VALUES('existing','127.0.0.1',80); INSERT INTO incidents(monitor_id,started_at_ms,reason) VALUES(1,1000,'old problem')"); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ms, err := s.ListEnabled(ctx)
	if err != nil || len(ms) != 1 || ms[0].OptionsJSON != "{}" {
		t.Fatalf("%v %v", ms, err)
	}
	i, err := s.OpenIncident(ctx, 1)
	if err != nil || i == nil || i.Reason != "old problem" {
		t.Fatalf("%v %v", i, err)
	}
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 7 {
		t.Fatalf("version %d: %v", version, err)
	}
}
