package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ncm/internal/database"
	"ncm/internal/monitor"
)

func TestPermanentMonitorDeletion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := database.Open(ctx, filepath.Join(t.TempDir(), "ncm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hash, err := HashPassword("test-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "admin", "admin", hash, true); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateUser(ctx, "operator1", "operator", hash, false); err != nil {
		t.Fatal(err)
	}
	m := database.Monitor{Name: "Router", GroupName: "Default", Type: "tcp", Host: "127.0.0.1", Port: 3306, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, Enabled: true, SoundName: "default", OptionsJSON: "{}"}
	mid, err := s.CreateMonitor(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	incident, err := s.StartIncident(ctx, mid, time.Now().Add(-time.Minute), "timeout")
	if err != nil {
		t.Fatal(err)
	}
	targets, err := s.ListEnabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e, err := monitor.New(ctx, s, targets, 2, map[string]monitor.Checker{"tcp": func(context.Context, database.Monitor) error { return errors.New("test failure") }})
	if err != nil {
		t.Fatal(err)
	}
	e.Start(ctx)
	defer e.Wait()
	a, err := NewAuth(s)
	if err != nil {
		t.Fatal(err)
	}
	handler := SecureHandler("NCM", s, e, NewManagement(s, e), a)
	call := func(method, path, body string, cookie *http.Cookie, csrf bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://ncm.test"+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set("X-NCM-Management", "1")
			req.Header.Set("Origin", "https://ncm.test")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s returned %d, wanted %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	login := func(name string) *http.Cookie {
		return call("POST", "/api/auth/login", fmt.Sprintf(`{"username":%q,"password":"test-password-123"}`, name), nil, true, 200).Result().Cookies()[0]
	}
	admin, op := login("admin"), login("operator1")
	path := fmt.Sprintf("/api/admin/monitors/%d/permanent", mid)
	call("DELETE", path, "{}", op, true, 403)
	call("DELETE", path, "{}", admin, false, 403)
	call("DELETE", path, "{}", admin, true, 200)
	if len(e.Snapshot()) != 0 {
		t.Fatal("deleted monitor still scheduled")
	}
	if _, err = s.GetMonitor(ctx, mid); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("deleted monitor still configured: %v", err)
	}
	d, err := s.IncidentDetail(ctx, incident.ID, 0)
	if err != nil || d.Event.Closed == nil || d.Event.Recovered != nil || d.Event.ClosureReason != "monitor_deleted" {
		t.Fatalf("incident history after delete: %+v %v", d, err)
	}
	w := call("GET", "/api/admin/audit", "", admin, false, 200)
	if !strings.Contains(w.Body.String(), path) {
		t.Fatal("delete action missing from audit")
	}
}
