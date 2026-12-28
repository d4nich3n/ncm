package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestDockerPersistenceAndVolatileRuntime(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "profiles.db")
	s, err := OpenDocker(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if second, e := OpenDocker(ctx, p); e == nil {
		second.Close()
		t.Fatal("second instance allowed")
	}
	if err = s.ConfigureRetention(1, 1); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateGroup(ctx, "DC"); err != nil {
		t.Fatal(err)
	}
	sid, err := s.CreateSound(ctx, "DC sound", "dc.wav", "audio/wav", []byte("sample-audio"))
	if err != nil {
		t.Fatal(err)
	}
	audio, err := s.SoundAudio(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	m := Monitor{Name: "Router", GroupName: "DC", Type: "tcp", Host: "127.0.0.1", Port: 1234, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: audio.Key, OptionsJSON: "{}", Enabled: true}
	mid, err := s.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "admin", "admin", "test-password-hash", true); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "operator", "operator", "test-operator-hash", false); err != nil {
		t.Fatal(err)
	}
	admin, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	op, err := s.UserByName(ctx, "operator")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err = s.CreateSession(ctx, "temporary-session", admin, now); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateSession(ctx, "operator-session", op, now); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SessionUser(ctx, "temporary-session", now); err != nil || got.ID != admin.ID {
		t.Fatalf("session %v %v", got, err)
	}
	if err = s.DeleteUser(ctx, op.ID, admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SessionUser(ctx, "operator-session", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session not invalidated: %v", err)
	}
	m, err = s.GetMonitor(ctx, mid)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RecordTransient(ctx, m, now.Add(-2*time.Second), now.Add(-time.Second), 1, "transient-streak"); err != nil {
		t.Fatal(err)
	}
	i, err := s.StartIncident(ctx, mid, now, "confirmed-down")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddIncidentNote(ctx, i.ID, "admin", "volatile-note", now); err != nil {
		t.Fatal(err)
	}
	if a, e := s.ActiveSoundAlerts(ctx); e != nil || len(a) != 1 {
		t.Fatalf("active alerts %v %v", a, e)
	}
	if err = s.AcknowledgeIncident(ctx, i.ID, "admin", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverIncident(ctx, i.ID, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if ev, e := s.ListEvents(ctx, EventFilter{View: "history", Limit: 20}); e != nil || ev.Total != 1 {
		t.Fatalf("recovered %v %v", ev, e)
	}
	if err = s.RecordAudit(ctx, AuditEvent{Actor: "admin", Action: "test-log", Target: "test", Outcome: "success", RemoteIP: "local"}); err != nil {
		t.Fatal(err)
	}
	if a, e := s.AuditEvents(ctx, 0); e != nil || len(a) != 1 {
		t.Fatalf("audit %v %v", a, e)
	}
	if _, err = s.PurgeHistory(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "INSERT INTO incidents(monitor_id,started_at_ms,reason) VALUES(999,1,'bad')"); err == nil {
		t.Fatal("runtime cross-schema guard failed")
	}
	if _, err = s.db.ExecContext(ctx, "INSERT INTO sessions VALUES('bad',999,1,1,1)"); err == nil {
		t.Fatal("session user constraint failed")
	}
	// A direct external SQLite reader cannot find any runtime table.
	disk, err := sql.Open("sqlite3", p)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = disk.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name IN ('incidents','incident_notes','transient_failures','audit_log','sessions','connectivity_events')").Scan(&count); err != nil || count != 0 {
		t.Fatalf("persistent runtime objects %d %v", count, err)
	}
	disk.Close()
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenDocker(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, e := s.GetMonitor(ctx, mid); e != nil || got.SoundName != audio.Key || got.GroupName != "DC" {
		t.Fatalf("profile lost %v %v", got, e)
	}
	if a, e := s.SoundAudio(ctx, sid); e != nil || string(a.Data) != "sample-audio" {
		t.Fatalf("sound lost %v %v", a, e)
	}
	if u, e := s.UserByName(ctx, "admin"); e != nil || u.PasswordHash != "test-password-hash" {
		t.Fatalf("user lost %v %v", u, e)
	}
	for _, table := range []string{"incidents", "incident_notes", "transient_failures", "audit_log", "sessions"} {
		if err = s.db.QueryRow("SELECT COUNT(*) FROM runtime." + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s survived restart: %d %v", table, count, err)
		}
	}
	if _, err = s.SessionUser(ctx, "temporary-session", now); !errors.Is(err, ErrNotFound) {
		t.Fatal("session survived")
	}
	// Delete a monitor with a new open incident, then prove history still works
	// during this runtime while its profile stays deleted.
	i, err = s.StartIncident(ctx, mid, now, "after restart")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteMonitor(ctx, mid); err != nil {
		t.Fatal(err)
	}
	if d, e := s.IncidentDetail(ctx, i.ID, 0); e != nil || d.Event.ClosureReason != "monitor_deleted" {
		t.Fatalf("delete history %v %v", d, e)
	}
}

func TestDockerImportOnlyProfiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "legacy.db")
	legacy, err := Open(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.CreateGroup(ctx, "LAB"); err != nil {
		t.Fatal(err)
	}
	sid, err := legacy.CreateSound(ctx, "custom", "tone.wav", "audio/wav", []byte("tone"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := legacy.SoundAudio(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	m := Monitor{Name: "imported", GroupName: "LAB", Type: "tcp", Host: "127.0.0.1", Port: 80, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: a.Key, OptionsJSON: "{}", Enabled: true}
	mid, err := legacy.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	m.Name = "deleted"
	dead, err := legacy.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.DeleteMonitor(ctx, dead); err != nil {
		t.Fatal(err)
	}
	if err = legacy.CreateUser(ctx, "admin", "admin", "legacy-hash", true); err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.StartIncident(ctx, mid, time.Now(), "legacy-history"); err != nil {
		t.Fatal(err)
	}
	if err = legacy.RecordAudit(ctx, AuditEvent{Actor: "admin", Action: "legacy-log"}); err != nil {
		t.Fatal(err)
	}
	legacy.Close()
	if s, e := OpenDocker(ctx, src); e == nil {
		s.Close()
		t.Fatal("opened standard database as profile")
	}
	s, err := OpenDocker(ctx, filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.ImportDockerProfiles(ctx, src); err != nil {
		t.Fatal(err)
	}
	if e := s.ImportDockerProfiles(ctx, src); e == nil {
		t.Fatal("overwrote existing profiles")
	}
	if got, e := s.GetMonitor(ctx, mid); e != nil || got.Name != "imported" || got.GroupName != "LAB" || got.SoundName != a.Key {
		t.Fatalf("import monitor %v %v", got, e)
	}
	if got, e := s.UserByName(ctx, "admin"); e != nil || got.PasswordHash != "legacy-hash" {
		t.Fatalf("import user %v %v", got, e)
	}
	if got, e := s.SoundAudio(ctx, sid); e != nil || string(got.Data) != "tone" {
		t.Fatalf("import sound %v %v", got, e)
	}
	for _, table := range []string{"incidents", "incident_notes", "transient_failures", "audit_log", "sessions"} {
		var n int
		if err = s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("imported forbidden %s: %d %v", table, n, err)
		}
	}
	m.Name = "new"
	newID, err := s.CreateMonitor(ctx, m)
	if err != nil || newID <= dead {
		t.Fatalf("sequence %d %v, last deleted %d", newID, err, dead)
	}
}

func TestDockerV7MultiGroupMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "profiles.db")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = old.Exec(dockerProfilesSQL); err != nil {
		t.Fatal(err)
	}
	if _, err = old.Exec("INSERT INTO monitor_groups(name) VALUES('Production'); INSERT INTO monitors(name,group_name,host,port) VALUES('Router','Production','127.0.0.1',6446)"); err != nil {
		t.Fatal(err)
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenDocker(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	monitors, err := s.ListEnabled(ctx)
	if err != nil || len(monitors) != 1 || len(monitors[0].Groups) != 1 || monitors[0].Groups[0].Name != "Production" {
		t.Fatalf("migration: %+v %v", monitors, err)
	}
	parent := monitors[0].Groups[0].ID
	if err = s.CreateChildGroup(ctx, "DB", &parent); err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var child int64
	for _, g := range groups {
		if g.ParentID != nil {
			child = g.ID
		}
	}
	m := monitors[0]
	m.GroupIDs = []int64{parent, child}
	if err = s.UpdateMonitor(ctx, m.ID, m); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartIncident(ctx, m.ID, time.Now(), "failed"); err != nil {
		t.Fatal(err)
	}
	page, err := s.ListEvents(ctx, EventFilter{View: "active", Group: "Production", Limit: 50})
	if err != nil || page.Total != 1 || len(page.Rows[0].Groups) != 2 {
		t.Fatalf("docker event: %+v %v", page, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenDocker(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	monitors, err = s.ListEnabled(ctx)
	if err != nil || len(monitors) != 1 || len(monitors[0].Groups) != 2 {
		t.Fatalf("restart: %+v %v", monitors, err)
	}
	page, err = s.ListEvents(ctx, EventFilter{View: "active", Limit: 50})
	if err != nil || page.Total != 0 {
		t.Fatalf("runtime persisted: %+v %v", page, err)
	}
}
