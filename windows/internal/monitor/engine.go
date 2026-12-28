package monitor

import (
	"context"
	"fmt"
	"log"
	"net"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"time"

	"ncm/internal/database"
)

const (
	Unknown = "UNKNOWN"
	Up      = "UP"
	Down    = "DOWN"
)

type incidentStore interface {
	OpenIncident(context.Context, int64) (*database.Incident, error)
	StartIncident(context.Context, int64, time.Time, string) (*database.Incident, error)
	RecoverIncident(context.Context, int64, time.Time) error
}

type transientStore interface {
	RecordTransient(context.Context, database.Monitor, time.Time, time.Time, int, string) error
}

type Checker func(context.Context, database.Monitor) error

func TCPCheck(ctx context.Context, m database.Monitor) error {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(m.Host, strconv.Itoa(m.Port)))
	if err != nil {
		return err
	}
	conn.Close()
	return nil
}

type Status struct {
	ID                   int64               `json:"id"`
	Name                 string              `json:"name"`
	Group                string              `json:"group"`
	Groups               []database.GroupRef `json:"groups,omitempty"`
	Type                 string              `json:"type"`
	Target               string              `json:"target"`
	State                string              `json:"state"`
	ConsecutiveFailures  int                 `json:"consecutive_failures"`
	ConsecutiveSuccesses int                 `json:"consecutive_successes"`
	FailureThreshold     int                 `json:"failure_threshold"`
	RecoveryThreshold    int                 `json:"recovery_threshold"`
	IntervalSeconds      int                 `json:"interval_seconds"`
	TimeoutSeconds       int                 `json:"timeout_seconds"`
	LastCheck            *time.Time          `json:"last_check,omitempty"`
	LastLatencyMS        *int64              `json:"last_latency_ms,omitempty"`
	LastError            string              `json:"last_error,omitempty"`
	PersistenceError     string              `json:"persistence_error,omitempty"`
	IncidentID           *int64              `json:"incident_id,omitempty"`
}

type runtime struct {
	mu           sync.RWMutex
	monitor      database.Monitor
	status       Status
	firstFailure time.Time
	incident     *database.Incident
	checker      Checker
	cancel       context.CancelFunc
	done         chan struct{}
}

type Engine struct {
	store    incidentStore
	mu       sync.RWMutex // protects runtime membership and lifecycle
	runtimes []*runtime
	slots    chan struct{}
	wg       sync.WaitGroup
	ctx      context.Context
	checkers map[string]Checker
	stopping bool
}

func New(ctx context.Context, store incidentStore, monitors []database.Monitor, limit int, checkers map[string]Checker) (*Engine, error) {
	if limit < 1 {
		return nil, fmt.Errorf("max concurrency must be positive")
	}
	e := &Engine{store: store, slots: make(chan struct{}, limit), checkers: checkers}
	for _, m := range monitors {
		r, err := e.newRuntime(ctx, m)
		if err != nil {
			return nil, err
		}
		e.runtimes = append(e.runtimes, r)
	}
	return e, nil
}

func (e *Engine) newRuntime(ctx context.Context, m database.Monitor) (*runtime, error) {
	check, ok := e.checkers[m.Type]
	if !ok || check == nil {
		return nil, fmt.Errorf("monitor %q: unsupported type %q", m.Name, m.Type)
	}
	if m.Type == "tcp" && (m.Port < 1 || m.Port > 65535) {
		return nil, fmt.Errorf("monitor %q: invalid TCP port", m.Name)
	}
	if m.IntervalSeconds < 1 || m.TimeoutSeconds < 1 || m.FailureThreshold < 1 || m.RecoveryThreshold < 1 {
		return nil, fmt.Errorf("monitor %q: invalid monitoring parameters", m.Name)
	}
	r := &runtime{monitor: m, checker: check, status: Status{
		ID: m.ID, Name: m.Name, Group: m.GroupName, Groups: m.Groups, Type: m.Type, Target: targetLabel(m), State: Unknown,
		IntervalSeconds: m.IntervalSeconds, TimeoutSeconds: m.TimeoutSeconds, FailureThreshold: m.FailureThreshold, RecoveryThreshold: m.RecoveryThreshold,
	}}
	i, err := e.store.OpenIncident(ctx, m.ID)
	if err != nil {
		return nil, fmt.Errorf("load incident for %q: %w", m.Name, err)
	}
	if i != nil {
		r.incident = i
		r.status.State = Down
		r.status.IncidentID = &i.ID
		r.status.LastError = i.Reason
	}
	return r, nil
}

func targetLabel(m database.Monitor) string {
	if m.Port == 0 {
		return m.Host
	}
	return net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
}

func (e *Engine) Start(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx != nil || e.stopping {
		return
	}
	e.ctx = ctx
	for _, r := range e.runtimes {
		e.startRuntime(r)
	}
}

// startRuntime and stopRuntime are called with the lifecycle mutex held.
func (e *Engine) startRuntime(r *runtime) {
	ctx, cancel := context.WithCancel(e.ctx)
	r.cancel = cancel
	r.done = make(chan struct{})
	e.wg.Add(1)
	go func() { defer e.wg.Done(); defer close(r.done); e.run(ctx, r) }()
}

func (e *Engine) stopRuntime(r *runtime) {
	if r.cancel != nil {
		r.cancel()
		<-r.done
	}
}

// Pause removes and fully stops one probe before a management DB transaction.
// Reconcile must subsequently restore the monitor if the transaction failed.
func (e *Engine) Pause(id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, r := range e.runtimes {
		if r.monitor.ID == id {
			e.stopRuntime(r)
			e.runtimes = append(e.runtimes[:i], e.runtimes[i+1:]...)
			return
		}
	}
}

// Reconcile preserves workers for unchanged monitor configs and stops or starts only affected workers.
func (e *Engine) Reconcile(ctx context.Context, monitors []database.Monitor) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx == nil || e.ctx.Err() != nil || e.stopping {
		return fmt.Errorf("monitoring engine is stopping or not started")
	}
	wanted := make(map[int64]database.Monitor, len(monitors))
	for _, m := range monitors {
		if e.checkers[m.Type] == nil {
			return fmt.Errorf("monitor %q: unsupported type %q", m.Name, m.Type)
		}
		if _, exists := wanted[m.ID]; exists {
			return fmt.Errorf("duplicate monitor ID %d", m.ID)
		}
		wanted[m.ID] = m
	}
	retained := make([]*runtime, 0, len(monitors))
	for _, r := range e.runtimes {
		m, exists := wanted[r.monitor.ID]
		if exists && reflect.DeepEqual(m, r.monitor) {
			retained = append(retained, r)
			delete(wanted, r.monitor.ID)
		} else {
			e.stopRuntime(r)
		}
	}
	e.runtimes = retained
	// Iterate in database order for stable presentation and load open incidents after old workers stop.
	for _, m := range monitors {
		if _, exists := wanted[m.ID]; !exists {
			continue
		}
		r, err := e.newRuntime(ctx, m)
		if err != nil {
			return err
		}
		e.runtimes = append(e.runtimes, r)
		e.startRuntime(r)
	}
	sort.Slice(e.runtimes, func(i, j int) bool { return e.runtimes[i].monitor.ID < e.runtimes[j].monitor.ID })
	return nil
}

func (e *Engine) Wait() {
	e.mu.Lock()
	e.stopping = true
	for _, r := range e.runtimes {
		if r.cancel != nil {
			r.cancel()
		}
	}
	e.mu.Unlock()
	e.wg.Wait()
}

func (e *Engine) Snapshot() []Status {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := make([]Status, 0, len(e.runtimes))
	for _, r := range e.runtimes {
		r.mu.RLock()
		result = append(result, r.status)
		r.mu.RUnlock()
	}
	return result
}

func (e *Engine) run(ctx context.Context, r *runtime) {
	for {
		select {
		case <-ctx.Done():
			return
		case e.slots <- struct{}{}:
		}
		if ctx.Err() != nil {
			<-e.slots
			return
		}
		started := time.Now()
		probeCtx, cancel := context.WithTimeout(ctx, time.Duration(r.monitor.TimeoutSeconds)*time.Second)
		err := r.checker(probeCtx, r.monitor)
		cancel()
		elapsed := time.Since(started).Milliseconds()
		<-e.slots
		if ctx.Err() != nil {
			return
		}
		e.record(ctx, r, time.Now().UTC(), elapsed, err)

		// Fixed delay after completion prevents overlapping checks for a monitor.
		timer := time.NewTimer(time.Duration(r.monitor.IntervalSeconds) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (e *Engine) record(ctx context.Context, r *runtime, checkedAt time.Time, latencyMS int64, checkErr error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := &r.status
	s.LastCheck = &checkedAt
	s.LastLatencyMS = &latencyMS

	if checkErr != nil {
		s.LastError = checkErr.Error()
		s.ConsecutiveSuccesses = 0
		if s.ConsecutiveFailures == 0 {
			r.firstFailure = checkedAt
		}
		if s.ConsecutiveFailures < r.monitor.FailureThreshold {
			s.ConsecutiveFailures++
		}
		if r.incident == nil && s.ConsecutiveFailures >= r.monitor.FailureThreshold {
			incident, err := e.store.StartIncident(ctx, r.monitor.ID, r.firstFailure, s.LastError)
			if err != nil {
				s.PersistenceError = err.Error()
				log.Printf("monitor %q: save problem: %v", r.monitor.Name, err)
				return
			}
			r.incident = incident
			s.IncidentID = &incident.ID
			s.State = Down
			s.PersistenceError = ""
			log.Printf("DOWN: %s: %s", r.monitor.Name, s.LastError)
		}
		return
	}

	// A successful check ends an unconfirmed failure streak. Never treat a confirmed
	// incident or a failed incident-persistence attempt as transient.
	transientError := ""
	if r.incident == nil && s.ConsecutiveFailures > 0 && s.ConsecutiveFailures < r.monitor.FailureThreshold {
		if store, ok := e.store.(transientStore); ok {
			if err := store.RecordTransient(ctx, r.monitor, r.firstFailure, checkedAt, s.ConsecutiveFailures, s.LastError); err != nil {
				transientError = err.Error()
				log.Printf("monitor %q: save transient failure: %v", r.monitor.Name, err)
			}
		}
	}
	s.LastError = ""
	s.ConsecutiveFailures = 0
	r.firstFailure = time.Time{}
	if s.ConsecutiveSuccesses < r.monitor.RecoveryThreshold {
		s.ConsecutiveSuccesses++
	}
	if r.incident != nil {
		if s.ConsecutiveSuccesses < r.monitor.RecoveryThreshold {
			return
		}
		if err := e.store.RecoverIncident(ctx, r.incident.ID, checkedAt); err != nil {
			s.PersistenceError = err.Error()
			log.Printf("monitor %q: save recovery: %v", r.monitor.Name, err)
			return
		}
		r.incident = nil
		s.IncidentID = nil
		log.Printf("RECOVERY: %s", r.monitor.Name)
	}
	s.PersistenceError = transientError
	s.State = Up
}
