package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestDeleteMonitorAndRetention(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "retention.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.ConfigureRetention(30, 180); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	monitor := Monitor{Name: "Test", GroupName: "Default", Type: "tcp", Host: "127.0.0.1", Port: 80, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, Enabled: true, SoundName: "default", OptionsJSON: "{}"}
	id, err := s.CreateMonitor(ctx, monitor)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := s.StartIncident(ctx, id, now.Add(-40*24*time.Hour), "expired")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddIncidentNote(ctx, expired.ID, "admin", "a note", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverIncident(ctx, expired.ID, now.Add(-31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	active, err := s.StartIncident(ctx, id, now.Add(-35*24*time.Hour), "active")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ListEvents(ctx, EventFilter{View: "history", Limit: 50})
	if err != nil || p.Total != 0 {
		t.Fatalf("expired event visible: %+v %v", p, err)
	}
	if _, err = s.IncidentDetail(ctx, expired.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired detail visible: %v", err)
	}
	if _, err = s.db.ExecContext(ctx, "INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(?,'admin','login','session','success','local'),(?,'admin','login','session','success','local')", now.Add(-181*24*time.Hour).UnixMilli(), now.Add(-40*24*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	result, err := s.PurgeHistory(ctx, now)
	if err != nil || result.Incidents != 1 || result.Notes != 1 || result.Audit != 1 {
		t.Fatalf("purge: %+v %v", result, err)
	}
	if i, e := s.OpenIncident(ctx, id); e != nil || i == nil || i.ID != active.ID {
		t.Fatalf("old active incident removed: %v %v", i, e)
	}
	if err = s.DeleteMonitor(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetMonitor(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("monitor not deleted: %v", err)
	}
	d, err := s.IncidentDetail(ctx, active.ID, 0)
	if err != nil || d.Event.Recovered != nil || d.Event.Closed == nil || d.Event.ClosureReason != "monitor_deleted" {
		t.Fatalf("history after delete: %+v %v", d, err)
	}
	next, err := s.CreateMonitor(ctx, monitor)
	if err != nil || next <= id {
		t.Fatalf("monitor ID reused: %d %v", next, err)
	}
	if err = s.ConfigureRetention(30, 30); err != nil {
		t.Fatal(err)
	}
	result, err = s.PurgeHistory(ctx, now)
	if err != nil || result.Audit != 1 {
		t.Fatalf("30-day audit purge: %+v %v", result, err)
	}
}
