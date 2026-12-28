package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSoundsAndEligibleAlerts(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "ncm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sounds, err := s.ListSounds(ctx)
	if err != nil || len(sounds) != 2 {
		t.Fatalf("builtins %v %v", sounds, err)
	}
	id, err := s.CreateSound(ctx, "Database alert", "database.wav", "audio/wav", []byte("test-store-data"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateSound(ctx, "database ALERT", "same.wav", "audio/wav", []byte("test")); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	sounds, err = s.ListSounds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var key string
	for _, sound := range sounds {
		if sound.ID == id {
			key = sound.Key
		}
	}
	if key == "" {
		t.Fatal("no custom key")
	}
	m := Monitor{Name: "Router", GroupName: "Default", Type: "tcp", Host: "127.0.0.1", Port: 3306, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: key, OptionsJSON: "{}", Enabled: true}
	mid, err := s.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteSound(ctx, id); !errors.Is(err, ErrConflict) {
		t.Fatalf("assigned deletion: %v", err)
	}
	if err = s.UpdateSound(ctx, id, "New name", "", "", nil); err != nil {
		t.Fatal(err)
	}
	file, err := s.SoundAudio(ctx, id)
	if err != nil || string(file.Data) != "test-store-data" || file.Key != key {
		t.Fatalf("file lost: %v %v", file, err)
	}
	now := time.Now()
	// Transient events never trigger alert eligibility.
	m, err = s.GetMonitor(ctx, mid)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RecordTransient(ctx, m, now.Add(-time.Second), now, 1, "timeout"); err != nil {
		t.Fatal(err)
	}
	check := func(n int) {
		t.Helper()
		a, err := s.ActiveSoundAlerts(ctx)
		if err != nil || len(a) != n {
			t.Fatalf("eligible alerts %v %v; wanted %d", a, err, n)
		}
	}
	check(0)
	i, err := s.StartIncident(ctx, mid, now, "timeout")
	if err != nil {
		t.Fatal(err)
	}
	check(1)
	if err = s.AcknowledgeIncident(ctx, i.ID, "operator", now); err != nil {
		t.Fatal(err)
	}
	check(0)
	if err = s.RecoverIncident(ctx, i.ID, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	j, err := s.StartIncident(ctx, mid, now.Add(2*time.Second), "retry")
	if err != nil {
		t.Fatal(err)
	}
	check(1)
	if err = s.RecoverIncident(ctx, j.ID, now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	check(0)
	m.SoundName = "none"
	if err = s.UpdateMonitor(ctx, mid, m); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartIncident(ctx, mid, now.Add(4*time.Second), "new"); err != nil {
		t.Fatal(err)
	}
	check(0)
	if err = s.DeleteSound(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteSound(ctx, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("builtin delete: %v", err)
	}
	m.SoundName = "unknown"
	if err = s.UpdateMonitor(ctx, mid, m); err == nil {
		t.Fatal("unknown sound accepted")
	}
}
