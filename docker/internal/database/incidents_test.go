package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrateV4AndEvents(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "step08.db")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{schema, "ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'", migrationV3, migrationV4, `PRAGMA user_version=4;
        INSERT INTO monitors(name,host,port) VALUES('Router','127.0.0.1',3306);
        INSERT INTO users(username,password_hash,role,created_at_ms) VALUES('admin','oldhash','admin',1000);
        INSERT INTO incidents(monitor_id,started_at_ms,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
        VALUES(1,1000,'old failure','Router','Default','tcp','127.0.0.1',3306)`} {
		if _, err = old.ExecContext(ctx, q); err != nil {
			old.Close()
			t.Fatal(err)
		}
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var ver int
	if err = s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&ver); err != nil || ver != 7 {
		t.Fatalf("version %v %v", ver, err)
	}
	u, err := s.UserByName(ctx, "admin")
	if err != nil || u.PasswordHash != "oldhash" {
		t.Fatalf("old user not preserved: %v", err)
	}
	now := time.Now()
	p, err := s.ListEvents(ctx, EventFilter{View: "active", Limit: 50})
	if err != nil || p.Total != 1 || p.Rows[0].Reason != "old failure" {
		t.Fatalf("old incident missing: %+v %v", p, err)
	}
	id := p.Rows[0].ID
	if err = s.AcknowledgeIncident(ctx, id, "operator1", now); err != nil {
		t.Fatal(err)
	}
	if err = s.AcknowledgeIncident(ctx, id, "admin", now); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate ack: %v", err)
	}
	if err = s.AddIncidentNote(ctx, id, "operator1", "Checked router", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverIncident(ctx, id, now); err != nil {
		t.Fatal(err)
	}
	d, err := s.IncidentDetail(ctx, id, 0)
	if err != nil || d.Event.Actor != "operator1" || d.Event.Recovered == nil || len(d.Notes) != 1 {
		t.Fatalf("detail: %+v %v", d, err)
	}
	p, err = s.ListEvents(ctx, EventFilter{View: "history", Status: "recovered", Ack: "yes", Limit: 50})
	if err != nil || p.Total != 1 {
		t.Fatalf("history: %+v %v", p, err)
	}
	m, err := s.GetMonitor(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for j := 1; j <= 2; j++ {
		start := now.Add(-time.Duration(j) * time.Minute)
		if err = s.RecordTransient(ctx, m, start, start.Add(5*time.Second), 1, "timeout"); err != nil {
			t.Fatal(err)
		}
		if err = s.RecordTransient(ctx, m, start, start.Add(5*time.Second), 1, "duplicate"); err != nil {
			t.Fatal(err)
		}
	}
	p, err = s.ListEvents(ctx, EventFilter{View: "transient", Limit: 50})
	if err != nil || p.Total != 2 {
		t.Fatalf("transient: %+v %v", p, err)
	}
	f, err := s.Flapping(ctx, now)
	if err != nil || len(f) != 1 || f[0].Episodes != 3 || f[0].Transients != 2 {
		t.Fatalf("flap: %+v %v", f, err)
	}
	f, err = s.Flapping(ctx, now.Add(11*time.Minute))
	if err != nil || len(f) != 0 {
		t.Fatalf("flap expiry: %+v %v", f, err)
	}
	if err = s.SetEnabled(ctx, m.ID, false); err != nil {
		t.Fatal(err)
	}
	f, err = s.Flapping(ctx, now)
	if err != nil || len(f) != 0 {
		t.Fatalf("disabled monitor flapping: %+v %v", f, err)
	}
}
