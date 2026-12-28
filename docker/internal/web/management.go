package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"ncm/internal/checks"
	"ncm/internal/database"
	"ncm/internal/monitor"
)

type Management struct {
	store     *database.Store
	engine    *monitor.Engine
	mu        sync.Mutex // serialize DB changes and runtime reconciliation
	testSlots chan struct{}
}

func NewManagement(store *database.Store, engine *monitor.Engine) *Management {
	return &Management{store: store, engine: engine, testSlots: make(chan struct{}, 2)}
}

// Step 05 has no user accounts yet. Admin API must be accessed through loopback,
// including the HTTP Host header. Use SSH forwarding from a trusted admin PC.
func localManagement(r *http.Request) bool {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(remote)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip = net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func mutationAllowed(r *http.Request) bool {
	if r.Method == "GET" || r.Method == "HEAD" {
		return true
	}
	if r.Header.Get("X-NCM-Management") != "1" {
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !strings.EqualFold(u.Host, r.Host) || u.Scheme != scheme {
			return false
		}
	}
	return true
}

func manageError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	message := "Internal management error"
	switch {
	case errors.Is(err, database.ErrNotFound):
		code = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, database.ErrConflict):
		code = http.StatusConflict
		message = err.Error()
	case errors.Is(err, database.ErrInvalid):
		code = http.StatusBadRequest
		message = err.Error()
	default:
		log.Printf("management: %v", err)
	}
	writeJSON(w, code, map[string]any{"error": message})
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid JSON request: " + err.Error()})
		return false
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Request must contain one JSON object"})
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid record ID"})
		return 0, false
	}
	return id, true
}

func normalizeMonitor(m *database.Monitor) {
	m.Name = strings.TrimSpace(m.Name)
	m.GroupName = strings.TrimSpace(m.GroupName)
	m.Host = strings.TrimSpace(m.Host)
	m.SoundName = strings.TrimSpace(m.SoundName)
	if m.SoundName == "" {
		m.SoundName = "default"
	}
	if strings.TrimSpace(m.OptionsJSON) == "" {
		m.OptionsJSON = "{}"
	}
	m.ID = 0
	m.ArchivedAtMS = nil
}

func validateMonitor(m database.Monitor) error {
	if err := database.ValidateMonitor(m); err != nil {
		return err
	}
	if err := checks.Validate(m); err != nil {
		return fmt.Errorf("%w: %v", database.ErrInvalid, err)
	}
	return nil
}

func (m *Management) sync() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	targets, err := m.store.ListEnabled(ctx)
	if err != nil {
		return err
	}
	for _, target := range targets {
		if err := checks.Validate(target); err != nil {
			return fmt.Errorf("monitor %q: %w", target.Name, err)
		}
	}
	return m.engine.Reconcile(ctx, targets)
}

// Every mutation runs under the same lock. Pause the affected old worker before
// changing its endpoint/enable state, so it cannot write a stale result after commit.
func (m *Management) mutate(w http.ResponseWriter, action func() error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	err := action()
	syncErr := m.sync() // also restores a paused worker if a transaction fails
	if err != nil {
		if syncErr != nil {
			log.Printf("management reconcile after failed mutation: %v", syncErr)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Change not saved; runtime reload also failed. Retry Reload engine or restart NCM.", "saved": false})
			return
		}
		manageError(w, err)
		return
	}
	if syncErr != nil {
		log.Printf("configuration saved but reconcile failed: %v", syncErr)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Configuration saved, but engine reload failed. Retry Reload engine or restart NCM.", "saved": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
}

func (m *Management) register(mux *http.ServeMux, authenticated bool) {
	wrap := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if authenticated {
				u, ok := principal(r)
				if !ok || u.Role != "admin" {
					deny(w, 403, "Administrator role required")
					return
				}
			} else if !localManagement(r) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Management requires a loopback connection. Use an SSH tunnel from your admin PC."})
				return
			}
			if !mutationAllowed(r) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Same-origin JSON management request required"})
				return
			}
			handler(w, r)
		}
	}
	if authenticated {
		mux.HandleFunc("POST /api/monitors/{id}/test", func(w http.ResponseWriter, r *http.Request) {
			if _, ok := principal(r); !ok {
				deny(w, 401, "Sign in required")
				return
			}
			id, ok := pathID(w, r)
			if !ok {
				return
			}
			target, err := m.store.GetMonitor(r.Context(), id)
			if err != nil {
				manageError(w, err)
				return
			}
			if !target.Enabled || target.ArchivedAtMS != nil {
				deny(w, 409, "Monitor is not enabled")
				return
			}
			select {
			case m.testSlots <- struct{}{}:
				defer func() { <-m.testSlots }()
			default:
				deny(w, 429, "Two manual tests are already running")
				return
			}
			timeout := target.TimeoutSeconds
			if timeout > 10 {
				timeout = 10
			}
			ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeout)*time.Second)
			defer cancel()
			started := time.Now()
			err = checks.Check(ctx, target)
			// Do not expose response payloads or probe credentials to operators.
			msg := "Connection test succeeded"
			if err != nil {
				msg = "Connection test failed"
			}
			writeJSON(w, 200, map[string]any{"ok": err == nil, "elapsed_ms": time.Since(started).Milliseconds(), "message": msg, "timeout_seconds": timeout})
		})
	}
	mux.HandleFunc("GET /api/admin/monitors", wrap(func(w http.ResponseWriter, r *http.Request) {
		rows, err := m.store.ListMonitors(r.Context())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}))
	mux.HandleFunc("POST /api/admin/monitors", wrap(func(w http.ResponseWriter, r *http.Request) {
		var target database.Monitor
		if !decodeRequest(w, r, &target) {
			return
		}
		normalizeMonitor(&target)
		if err := validateMonitor(target); err != nil {
			manageError(w, err)
			return
		}
		m.mutate(w, func() error { _, err := m.store.CreateMonitor(r.Context(), target); return err })
	}))
	mux.HandleFunc("PUT /api/admin/monitors/{id}", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var target database.Monitor
		if !decodeRequest(w, r, &target) {
			return
		}
		normalizeMonitor(&target)
		if err := validateMonitor(target); err != nil {
			manageError(w, err)
			return
		}
		m.mutate(w, func() error {
			old, err := m.store.GetMonitor(r.Context(), id)
			if err != nil {
				return err
			}
			if old.ArchivedAtMS != nil {
				return fmt.Errorf("%w: restore archived monitor first", database.ErrConflict)
			}
			m.engine.Pause(id)
			return m.store.UpdateMonitor(r.Context(), id, target)
		})
	}))
	mux.HandleFunc("POST /api/admin/monitors/{id}/enabled", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if !decodeRequest(w, r, &req) {
			return
		}
		if req.Enabled == nil {
			manageError(w, fmt.Errorf("%w: enabled is required", database.ErrInvalid))
			return
		}
		m.mutate(w, func() error {
			old, err := m.store.GetMonitor(r.Context(), id)
			if err != nil {
				return err
			}
			if old.ArchivedAtMS != nil {
				return fmt.Errorf("%w: restore archived monitor first", database.ErrConflict)
			}
			if *req.Enabled {
				if err := validateMonitor(old); err != nil {
					return err
				}
			}
			if old.Enabled == *req.Enabled {
				return nil
			}
			m.engine.Pause(id)
			return m.store.SetEnabled(r.Context(), id, *req.Enabled)
		})
	}))
	mux.HandleFunc("DELETE /api/admin/monitors/{id}", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		m.mutate(w, func() error {
			if _, err := m.store.GetMonitor(r.Context(), id); err != nil {
				return err
			}
			m.engine.Pause(id)
			return m.store.ArchiveMonitor(r.Context(), id)
		})
	}))
	// Keep the legacy DELETE route above as archive: older open tabs must
	// never accidentally turn an Archive click into a permanent deletion.
	mux.HandleFunc("DELETE /api/admin/monitors/{id}/permanent", wrap(func(w http.ResponseWriter, r *http.Request) {
		if !authenticated {
			deny(w, 403, "Authenticated administrator required")
			return
		}
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		m.mutate(w, func() error {
			if _, err := m.store.GetMonitor(r.Context(), id); err != nil {
				return err
			}
			m.engine.Pause(id)
			return m.store.DeleteMonitor(r.Context(), id)
		})
	}))
	mux.HandleFunc("POST /api/admin/monitors/{id}/restore", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		m.mutate(w, func() error { return m.store.RestoreMonitor(r.Context(), id) })
	}))
	mux.HandleFunc("GET /api/admin/groups", wrap(func(w http.ResponseWriter, r *http.Request) {
		rows, err := m.store.ListGroups(r.Context())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}))
	mux.HandleFunc("POST /api/admin/groups", wrap(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name     string `json:"name"`
			ParentID *int64 `json:"parent_id"`
		}
		if !decodeRequest(w, r, &req) {
			return
		}
		m.mutate(w, func() error { return m.store.CreateChildGroup(r.Context(), strings.TrimSpace(req.Name), req.ParentID) })
	}))
	mux.HandleFunc("PUT /api/admin/groups/{id}", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var req struct {
			Name     string `json:"name"`
			ParentID *int64 `json:"parent_id"`
		}
		if !decodeRequest(w, r, &req) {
			return
		}
		m.mutate(w, func() error { return m.store.RenameGroup(r.Context(), id, strings.TrimSpace(req.Name)) })
	}))
	mux.HandleFunc("DELETE /api/admin/groups/{id}", wrap(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		m.mutate(w, func() error { return m.store.DeleteGroup(r.Context(), id) })
	}))
	mux.HandleFunc("POST /api/admin/reload", wrap(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if err := m.sync(); err != nil {
			log.Printf("management reload: %v", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Engine reload failed; review server log."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": true})
	}))
	mux.HandleFunc("POST /api/admin/test", wrap(func(w http.ResponseWriter, r *http.Request) {
		var target database.Monitor
		if !decodeRequest(w, r, &target) {
			return
		}
		normalizeMonitor(&target)
		if err := validateMonitor(target); err != nil {
			manageError(w, err)
			return
		}
		select {
		case m.testSlots <- struct{}{}:
			defer func() { <-m.testSlots }()
		default:
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "Two manual tests are already running"})
			return
		}
		timeout := target.TimeoutSeconds
		if timeout > 10 {
			timeout = 10
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeout)*time.Second)
		defer cancel()
		started := time.Now()
		err := checks.Check(ctx, target)
		msg := "Connection test succeeded"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "elapsed_ms": time.Since(started).Milliseconds(), "message": msg, "timeout_seconds": timeout})
	}))
}
