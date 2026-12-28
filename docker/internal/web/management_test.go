package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"ncm/internal/database"
	"ncm/internal/monitor"
)

func TestManagementLifecycleAndGuard(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := database.Open(ctx, filepath.Join(t.TempDir(), "ncm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	engine, err := monitor.New(ctx, s, nil, 2, map[string]monitor.Checker{"tcp": func(context.Context, database.Monitor) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	engine.Start(ctx)
	defer engine.Wait()
	h := Handler("NCM", s, engine, NewManagement(s, engine))
	call := func(method, path, remote, host, origin string, header bool, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://"+host+path, bytes.NewReader(data))
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		if header {
			r.Header.Set("X-NCM-Management", "1")
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	path := "/api/admin/monitors"
	call("GET", path, "192.0.2.5:1000", "127.0.0.1:18080", "", false, nil, 403)
	call("GET", path, "127.0.0.1:1000", "evil.example:18080", "", false, nil, 403)
	call("POST", path, "127.0.0.1:1000", "127.0.0.1:18080", "http://evil.example", true, nil, 403)
	call("POST", path, "127.0.0.1:1000", "127.0.0.1:18080", "", false, nil, 403)
	local := func(method, path string, body any, status int) *httptest.ResponseRecorder {
		return call(method, path, "127.0.0.1:1000", "127.0.0.1:18080", "http://127.0.0.1:18080", true, body, status)
	}
	local("GET", "/manage/monitors", nil, 200)
	local("GET", "/assets/manage-model.js", nil, 200)
	local("POST", "/api/admin/groups", map[string]string{"name": "LAB"}, 200)
	m := database.Monitor{Name: "TCP test", GroupName: "LAB", Type: "tcp", Host: "127.0.0.1", Port: 80, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, SoundName: "default", OptionsJSON: "{}", Enabled: true}
	local("POST", path, m, 200)
	if len(engine.Snapshot()) != 1 {
		t.Fatal("monitor not loaded automatically")
	}
	rows, err := s.ListMonitors(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("monitors %v %v", rows, err)
	}
	id := strconv.FormatInt(rows[0].ID, 10)
	m.Port = 81
	local("PUT", path+"/"+id, m, 200)
	if engine.Snapshot()[0].Target != "127.0.0.1:81" {
		t.Fatal("target not updated")
	}
	local("POST", path+"/"+id+"/enabled", map[string]bool{"enabled": false}, 200)
	if len(engine.Snapshot()) != 0 {
		t.Fatal("disabled target still active")
	}
	local("DELETE", path+"/"+id, map[string]any{}, 200)
	local("POST", path+"/"+id+"/restore", map[string]any{}, 200)
	local("POST", path+"/"+id+"/enabled", map[string]bool{"enabled": true}, 200)
	if len(engine.Snapshot()) != 1 {
		t.Fatal("restored monitor not enabled")
	}
	local(http.MethodGet, path, nil, 200)
}
