package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestMultiGroupLifecycle(t *testing.T) {
	ctx := context.Background()
	s, e := Open(ctx, filepath.Join(t.TempDir(), "data.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.CreateGroup(ctx, "DC"); e != nil {
		t.Fatal(e)
	}
	if e = s.CreateGroup(ctx, "DR"); e != nil {
		t.Fatal(e)
	}
	if e = s.CreateGroup(ctx, "Critical"); e != nil {
		t.Fatal(e)
	}
	groups, e := s.ListGroups(ctx)
	if e != nil {
		t.Fatal(e)
	}
	find := func(name string) Group {
		for _, g := range groups {
			if g.Name == name {
				return g
			}
		}
		t.Fatalf("missing %s", name)
		return Group{}
	}
	dc, dr, crit := find("DC"), find("DR"), find("Critical")
	if e = s.CreateChildGroup(ctx, "Database", &dc.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.CreateChildGroup(ctx, "Database", &dr.ID); e != nil {
		t.Fatal(e)
	}
	groups, e = s.ListGroups(ctx)
	if e != nil {
		t.Fatal(e)
	}
	child := find("DC / Database")
	if e = s.CreateChildGroup(ctx, "Too deep", &child.ID); e == nil {
		t.Fatal("accepted grandchild")
	}
	m := Monitor{Name: "Router VIP", GroupIDs: []int64{child.ID, dc.ID, crit.ID, crit.ID}, Type: "tcp", Host: "127.0.0.1", Port: 6446, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: "default", OptionsJSON: "{}", Enabled: true}
	id, e := s.CreateMonitor(ctx, m)
	if e != nil {
		t.Fatal(e)
	}
	enabled, e := s.ListEnabled(ctx)
	if e != nil || len(enabled) != 1 || len(enabled[0].Groups) != 3 {
		t.Fatalf("enabled=%+v err=%v", enabled, e)
	}
	groups, e = s.ListGroups(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if find("DC").Enabled != 1 || find("DC / Database").Enabled != 1 || find("Critical").Enabled != 1 {
		t.Fatal(groups)
	}
	if e = s.DeleteGroup(ctx, dc.ID); e == nil {
		t.Fatal("deleted in-use parent")
	}
	i, e := s.StartIncident(ctx, id, time.Now(), "test")
	if e != nil {
		t.Fatal(e)
	}
	for _, g := range []string{"DC", "DC / Database", "Critical"} {
		page, e := s.ListEvents(ctx, EventFilter{View: "active", Group: g, Limit: 50})
		if e != nil || page.Total != 1 || len(page.Rows[0].Groups) != 3 {
			t.Fatalf("event group %s: %+v %v", g, page, e)
		}
	}
	if e = s.RenameGroup(ctx, dc.ID, "Production"); e != nil {
		t.Fatal(e)
	}
	got, e := s.GetMonitor(ctx, id)
	if e != nil || len(got.Groups) != 3 || got.GroupName != "Production / Database" {
		t.Fatalf("renamed %+v %v", got, e)
	}
	if e = s.RecoverIncident(ctx, i.ID, time.Now()); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListEvents(ctx, EventFilter{View: "history", Group: "DC", Limit: 50})
	if e != nil || page.Total != 1 {
		t.Fatalf("historical snapshot: %+v %v", page, e)
	}
	m.GroupIDs = []int64{crit.ID}
	if e = s.UpdateMonitor(ctx, id, m); e != nil {
		t.Fatal(e)
	}
	got, e = s.GetMonitor(ctx, id)
	if e != nil || len(got.Groups) != 1 || got.Groups[0].ID != crit.ID {
		t.Fatalf("updated %+v %v", got, e)
	}
	if e = s.DeleteGroup(ctx, child.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteGroup(ctx, dc.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteMonitor(ctx, id); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteGroup(ctx, crit.ID); e != nil {
		t.Fatal(e)
	}
}
