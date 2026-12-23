package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestRoleSessionPolicy(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(context.Context, string) (*Store, error)
	}{
		{"standard", Open}, {"docker", OpenDocker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, err := tc.open(ctx, filepath.Join(t.TempDir(), "auth.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(s.CreateUser(ctx, "admin", "admin", "hash", true))
			must(s.CreateUser(ctx, "operator1", "operator", "hash", false))
			admin, err := s.UserByName(ctx, "admin")
			must(err)
			op, err := s.UserByName(ctx, "operator1")
			must(err)
			now := time.Unix(1700000000, 0)
			valid := func(token string, at time.Time, want User) {
				t.Helper()
				u, err := s.SessionUser(ctx, token, at)
				if err != nil || u.ID != want.ID {
					t.Fatalf("%s: %v %v", token, u, err)
				}
			}
			invalid := func(token string, at time.Time) {
				t.Helper()
				if _, err := s.SessionUser(ctx, token, at); !errors.Is(err, ErrNotFound) {
					t.Fatalf("%s expected revoked/expired: %v", token, err)
				}
			}
			must(s.CreateSession(ctx, "admin-idle", admin, now))
			valid("admin-idle", now.Add(29*time.Minute), admin)
			invalid("admin-idle", now.Add(59*time.Minute))
			must(s.CreateSession(ctx, "admin-active", admin, now))
			for elapsed := 10 * time.Minute; elapsed < 8*time.Hour; elapsed += 10 * time.Minute {
				valid("admin-active", now.Add(elapsed), admin)
			}
			invalid("admin-active", now.Add(8*time.Hour))
			must(s.CreateSession(ctx, "operator-idle", op, now))
			must(s.CreateSession(ctx, "operator-other-device", op, now))
			later := now.Add(365 * 24 * time.Hour)
			// A new login purges expired admin sessions, not operator sessions.
			must(s.CreateSession(ctx, "new-admin", admin, later))
			valid("operator-idle", later, op)
			valid("operator-other-device", later, op)
			var count int
			must(s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE token_hash IN ('admin-idle','admin-active')").Scan(&count))
			if count != 0 {
				t.Fatalf("expired admin sessions not cleaned: %d", count)
			}
			must(s.DeleteSession(ctx, "operator-idle"))
			invalid("operator-idle", later)
			valid("operator-other-device", later, op)
			must(s.ChangePassword(ctx, op.ID, "hash", "newhash"))
			invalid("operator-other-device", later)
			op, err = s.UserByName(ctx, "operator1")
			must(err)
			must(s.CreateSession(ctx, "disable", op, later))
			must(s.UpdateUser(ctx, op.ID, admin.ID, "operator", false, ""))
			invalid("disable", later)
			must(s.UpdateUser(ctx, op.ID, admin.ID, "operator", true, ""))
			op, err = s.UserByName(ctx, "operator1")
			must(err)
			must(s.CreateSession(ctx, "role-change", op, later))
			must(s.UpdateUser(ctx, op.ID, admin.ID, "admin", true, ""))
			invalid("role-change", later)
		})
	}
}
