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
		{"standard", Open},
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
			// Sessions issued before upgrade had a finite nonzero deadline.
			// Such tokens must not become unlimited or revive after expiration.
			must(s.CreateSession(ctx, "legacy-operator", op, now))
			_, err = s.db.ExecContext(ctx, "UPDATE sessions SET expires_at_ms=? WHERE token_hash=?", now.Add(8*time.Hour).UnixMilli(), "legacy-operator")
			must(err)
			valid("legacy-operator", now.Add(time.Minute), op)
			invalid("legacy-operator", now.Add(9*time.Hour))
			later := now.Add(365 * 24 * time.Hour)
			// A new login purges expired admin sessions, not operator sessions.
			must(s.CreateSession(ctx, "new-admin", admin, later))
			valid("operator-idle", later, op)
			valid("operator-other-device", later, op)
			var count int
			must(s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE token_hash IN ('admin-idle','admin-active','legacy-operator')").Scan(&count))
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

func TestNativeOperatorSessionSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "native.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "operator1", "operator", "hash", false); err != nil {
		s.Close()
		t.Fatal(err)
	}
	op, err := s.UserByName(ctx, "operator1")
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	now := time.Now()
	if err = s.CreateSession(ctx, "persistent", op, now); err != nil {
		s.Close()
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.SessionUser(ctx, "persistent", now.Add(24*time.Hour))
	if err != nil || got.ID != op.ID {
		t.Fatalf("persistent operator session: %v %v", got, err)
	}
}
