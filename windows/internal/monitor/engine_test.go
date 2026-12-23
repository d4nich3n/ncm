package monitor

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"ncm/internal/database"
)

type fakeStore struct {
	incident *database.Incident
	created  int
	closed   int
}

func (f *fakeStore) OpenIncident(context.Context, int64) (*database.Incident, error) {
	return f.incident, nil
}
func (f *fakeStore) StartIncident(_ context.Context, _ int64, at time.Time, reason string) (*database.Incident, error) {
	f.created++
	f.incident = &database.Incident{ID: int64(f.created), StartedAt: at, Reason: reason}
	return f.incident, nil
}
func (f *fakeStore) RecoverIncident(context.Context, int64, time.Time) error {
	f.closed++
	f.incident = nil
	return nil
}

func TestThresholdsAndRestart(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{}
	m := database.Monitor{ID: 1, Name: "test", Type: "tcp", Host: "127.0.0.1", Port: 80,
		IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2}
	checkers := map[string]Checker{"tcp": TCPCheck}
	e, err := New(ctx, store, []database.Monitor{m}, 1, checkers)
	if err != nil {
		t.Fatal(err)
	}
	r := e.runtimes[0]
	now := time.Now()
	fail := errors.New("connection refused")
	e.record(ctx, r, now, 1, nil)
	e.record(ctx, r, now, 1, fail)
	e.record(ctx, r, now, 1, fail)
	if r.status.State != Up || store.created != 0 {
		t.Fatal("premature incident for transient failure")
	}
	e.record(ctx, r, now, 1, nil)
	for j := 0; j < 5; j++ {
		e.record(ctx, r, now.Add(time.Duration(j)*time.Second), 1, fail)
	}
	if r.status.State != Down || store.created != 1 {
		t.Fatal("failure threshold should create exactly one incident")
	}
	e, err = New(ctx, store, []database.Monitor{m}, 1, checkers)
	if err != nil {
		t.Fatal(err)
	}
	r = e.runtimes[0]
	if r.status.State != Down {
		t.Fatal("restart must restore open incident")
	}
	e.record(ctx, r, now.Add(6*time.Second), 1, nil)
	if r.status.State != Down || store.closed != 0 {
		t.Fatal("premature recovery")
	}
	e.record(ctx, r, now.Add(7*time.Second), 1, nil)
	if r.status.State != Up || store.closed != 1 {
		t.Fatal("recovery threshold not applied")
	}
}

func TestTCPCheck(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, p, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := TCPCheck(ctx, database.Monitor{Host: host, Port: port}); err != nil {
		t.Fatal(err)
	}
}

type staticStore struct{}

func (staticStore) OpenIncident(context.Context, int64) (*database.Incident, error) { return nil, nil }
func (staticStore) StartIncident(context.Context, int64, time.Time, string) (*database.Incident, error) {
	return nil, errors.New("unexpected incident")
}
func (staticStore) RecoverIncident(context.Context, int64, time.Time) error {
	return errors.New("unexpected recovery")
}

func TestDynamicReconcile(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan int64, 10)
	check := func(ctx context.Context, m database.Monitor) error { calls <- m.ID; return nil }
	m := database.Monitor{ID: 1, Name: "A", Type: "tcp", Host: "127.0.0.1", Port: 80, IntervalSeconds: 30, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, Enabled: true}
	e, err := New(ctx, staticStore{}, []database.Monitor{m}, 2, map[string]Checker{"tcp": check})
	if err != nil {
		t.Fatal(err)
	}
	e.Start(ctx)
	defer e.Wait()
	select {
	case id := <-calls:
		if id != 1 {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	first := e.runtimes[0]
	n := m
	n.ID = 2
	n.Name = "B"
	if err := e.Reconcile(ctx, []database.Monitor{m, n}); err != nil {
		t.Fatal(err)
	}
	if len(e.runtimes) != 2 || e.runtimes[0] != first {
		t.Fatal("unchanged worker restarted")
	}
	select {
	case id := <-calls:
		if id != 2 {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("new worker did not start")
	}
	e.Pause(1)
	if len(e.Snapshot()) != 1 || e.Snapshot()[0].ID != 2 {
		t.Fatal("paused worker still registered")
	}
	m.Port = 81
	if err := e.Reconcile(ctx, []database.Monitor{m, n}); err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-calls:
		if id != 1 {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("edited worker did not start")
	}
	if e.Snapshot()[0].Target != "127.0.0.1:81" {
		t.Fatal("old target still displayed")
	}
	if err := e.Reconcile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if len(e.Snapshot()) != 0 {
		t.Fatal("all workers should stop")
	}
}

type transientFake struct {
	fakeStore
	episodes   int
	count      int
	start, end time.Time
}

func (f *transientFake) RecordTransient(_ context.Context, _ database.Monitor, start, end time.Time, count int, _ string) error {
	f.episodes++
	f.count = count
	f.start = start
	f.end = end
	return nil
}
func TestTransientEpisodes(t *testing.T) {
	ctx := context.Background()
	f := &transientFake{}
	m := database.Monitor{ID: 1, Name: "test", Type: "tcp", Host: "127.0.0.1", Port: 80, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2}
	e, err := New(ctx, f, []database.Monitor{m}, 1, map[string]Checker{"tcp": TCPCheck})
	if err != nil {
		t.Fatal(err)
	}
	r := e.runtimes[0]
	now := time.Now()
	failure := errors.New("timeout")
	e.record(ctx, r, now, 1, nil)
	e.record(ctx, r, now.Add(time.Second), 1, failure)
	e.record(ctx, r, now.Add(2*time.Second), 1, failure)
	if f.episodes != 0 {
		t.Fatal("incomplete streak recorded")
	}
	e.record(ctx, r, now.Add(3*time.Second), 1, nil)
	if f.episodes != 1 || f.count != 2 || f.created != 0 || r.status.State != Up || !f.start.Equal(now.Add(time.Second)) {
		t.Fatalf("transient: %+v", f)
	}
	for j := 4; j <= 6; j++ {
		e.record(ctx, r, now.Add(time.Duration(j)*time.Second), 1, failure)
	}
	e.record(ctx, r, now.Add(7*time.Second), 1, nil)
	e.record(ctx, r, now.Add(8*time.Second), 1, failure)
	e.record(ctx, r, now.Add(9*time.Second), 1, nil)
	e.record(ctx, r, now.Add(10*time.Second), 1, nil)
	if f.episodes != 1 || f.created != 1 || f.closed != 1 {
		t.Fatalf("confirmed problem counted twice: %+v", f)
	}
}
