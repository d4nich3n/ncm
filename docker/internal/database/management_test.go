package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestManagementLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "ncm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.CreateGroup(ctx, "Production"); err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListGroups(ctx)
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups %v %v", groups, err)
	}
	var gid int64
	for _, g := range groups {
		if g.Name == "Production" {
			gid = g.ID
		}
	}
	m := Monitor{Name: "Writer", GroupName: "Production", Type: "tcp", Host: "127.0.0.1", Port: 3306, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: "default", OptionsJSON: "{}", Enabled: true}
	id, err := s.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMonitor(ctx, m); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	i, err := s.StartIncident(ctx, id, time.Now(), "timeout")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RenameGroup(ctx, gid, "Database"); err != nil {
		t.Fatal(err)
	}
	groups, err = s.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, g := range groups {
		if g.ID == gid && g.Name == "Database" && g.Enabled == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("rename/count: %v", groups)
	}
	m, err = s.GetMonitor(ctx, id)
	if err != nil || m.GroupName != "Database" {
		t.Fatalf("rename monitor: %v %v", m, err)
	}
	if err := s.DeleteGroup(ctx, gid); !errors.Is(err, ErrConflict) {
		t.Fatalf("assigned group deletion: %v", err)
	}
	m.Port = 3307
	if err := s.UpdateMonitor(ctx, id, m); err != nil {
		t.Fatal(err)
	}
	var reason, name, group string
	var oldPort int
	var recovered, closed int
	if err := s.db.QueryRowContext(ctx, `SELECT closure_reason,monitor_name,monitor_group,monitor_port,recovered_at_ms IS NOT NULL,closed_at_ms IS NOT NULL FROM incidents WHERE id=?`, i.ID).Scan(&reason, &name, &group, &oldPort, &recovered, &closed); err != nil {
		t.Fatal(err)
	}
	if reason != "configuration_changed" || name != "Writer" || group != "Production" || oldPort != 3306 || recovered != 0 || closed != 1 {
		t.Fatalf("incorrect historical snapshot: %s %s %s %d %d %d", reason, name, group, oldPort, recovered, closed)
	}
	i2, err := s.StartIncident(ctx, id, time.Now(), "new timeout")
	if err != nil || i2.ID == i.ID {
		t.Fatalf("new incident: %v %v", i2, err)
	}
	if err := s.SetEnabled(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	open, err := s.OpenIncident(ctx, id)
	if err != nil || open != nil {
		t.Fatalf("disable incident: %v %v", open, err)
	}
	if err := s.SetEnabled(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveMonitor(ctx, id); err != nil {
		t.Fatal(err)
	}
	enabled, err := s.ListEnabled(ctx)
	if err != nil || len(enabled) != 0 {
		t.Fatalf("archived still enabled: %v %v", enabled, err)
	}
	if err := s.RestoreMonitor(ctx, id); err != nil {
		t.Fatal(err)
	}
	m, err = s.GetMonitor(ctx, id)
	if err != nil || m.Enabled || m.ArchivedAtMS != nil {
		t.Fatalf("restored monitor must be disabled: %v %v", m, err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM incidents").Scan(&count); err != nil || count != 2 {
		t.Fatalf("history count %d: %v", count, err)
	}
}
