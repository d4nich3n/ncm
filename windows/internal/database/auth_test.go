package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestUsersAndSessions(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.CreateUser(ctx, "admin", "admin", "hash", true); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "admin2", "admin", "hash", true); !errors.Is(err, ErrConflict) {
		t.Fatalf("second bootstrap: %v", err)
	}
	if err = s.CreateUser(ctx, "operator1", "operator", "oldhash", false); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "OPERATOR1", "operator", "hash", false); !errors.Is(err, ErrConflict) {
		t.Fatalf("case duplicate: %v", err)
	}
	admin, err := s.UserByName(ctx, "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	op, err := s.UserByName(ctx, "operator1")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.UpdateUser(ctx, admin.ID, op.ID, "operator", true, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("last admin demotion: %v", err)
	}
	now := time.Now()
	if err = s.CreateSession(ctx, "token1", admin, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SessionUser(ctx, "token1", now.Add(31*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("idle expiry: %v", err)
	}
	if err = s.CreateSession(ctx, "token2", op, now); err != nil {
		t.Fatal(err)
	}
	if u, err := s.SessionUser(ctx, "token2", now.Add(time.Minute)); err != nil || u.Role != "operator" {
		t.Fatalf("session %v %v", u, err)
	}
	if err = s.UpdateUser(ctx, op.ID, admin.ID, "operator", false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SessionUser(ctx, "token2", now.Add(time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled session: %v", err)
	}
	if err = s.CreateSession(ctx, "token3", op, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("disabled login race: %v", err)
	}
	if err = s.UpdateUser(ctx, op.ID, admin.ID, "operator", true, "newhash"); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateSession(ctx, "token4", op, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("old password race: %v", err)
	}
}
