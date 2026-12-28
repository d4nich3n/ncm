package database

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestSortedEventPages(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "sort.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.ExecContext(ctx, "INSERT INTO monitors(name,host,port) VALUES('Router','127.0.0.1',1234)"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 65; i++ {
		_, err = s.db.ExecContext(ctx, "INSERT INTO transient_failures(monitor_id,started_at_ms,recovered_at_ms,failures,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port) VALUES(1,?,?,?,?,?,'LAB','tcp','127.0.0.1',1234)", i*1000, i*1000+i, 1, "timeout", fmt.Sprintf("Monitor %02d", 66-i))
		if err != nil {
			t.Fatal(err)
		}
	}
	f := EventFilter{View: "transient", Group: "LAB", Sort: "name", Dir: "asc", Limit: 50}
	a, err := s.ListEvents(ctx, f)
	if err != nil || a.Total != 65 || len(a.Rows) != 50 || a.Rows[0].Name != "Monitor 01" {
		t.Fatalf("first page %v %v", a, err)
	}
	f.Offset = 50
	b, err := s.ListEvents(ctx, f)
	if err != nil || len(b.Rows) != 15 || b.Rows[0].Name != "Monitor 51" {
		t.Fatalf("second page %v %v", b, err)
	}
	f.Sort = "name; DROP TABLE monitors"
	if _, err = s.ListEvents(ctx, f); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid sort not rejected: %v", err)
	}
}

func TestSortedAuditSnapshot(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "audit-sort.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < 205; i++ {
		if err = s.RecordAudit(ctx, AuditEvent{Actor: fmt.Sprintf("actor%03d", 204-i), Action: "login", Target: "session", Outcome: "success", RemoteIP: "127.0.0.1"}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.SortedAuditEvents(ctx, "actor", "asc", 0, 0)
	if err != nil || len(a.Rows) != 200 || !a.More || a.Rows[0].Actor != "actor000" {
		t.Fatalf("first audit page: %v %v", a, err)
	}
	if err = s.RecordAudit(ctx, AuditEvent{Actor: "aaa", Action: "login", Target: "session", Outcome: "success", RemoteIP: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	b, err := s.SortedAuditEvents(ctx, "actor", "asc", 200, a.Anchor)
	if err != nil || len(b.Rows) != 5 || b.More || b.Rows[0].Actor != "actor200" {
		t.Fatalf("next audit page: %v %v", b, err)
	}
	if _, err = s.SortedAuditEvents(ctx, "actor", "desc; DROP TABLE audit_log", 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad audit direction: %v", err)
	}
}
