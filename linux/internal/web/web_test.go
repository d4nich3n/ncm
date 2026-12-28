package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ncm/internal/monitor"
)

type fakeDB struct{ err error }

func (d fakeDB) Ping(context.Context) error { return d.err }

type fakeEngine struct{}

func (fakeEngine) Snapshot() []monitor.Status {
	return []monitor.Status{{ID: 1, State: monitor.Up}}
}

func TestHealth(t *testing.T) {
	for _, tt := range []struct {
		db   fakeDB
		code int
		want string
	}{
		{fakeDB{}, 200, "ok"},
		{fakeDB{errors.New("unavailable")}, 503, "degraded"},
	} {
		w := httptest.NewRecorder()
		Handler("NCM", tt.db, fakeEngine{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if w.Code != tt.code {
			t.Fatalf("expected %d, got %d", tt.code, w.Code)
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result["status"] != tt.want || result["monitoring"] != "running" || result["monitor_count"] != float64(1) {
			t.Fatalf("unexpected response: %v", result)
		}
	}
}

func TestRoutes(t *testing.T) {
	h := Handler("NCM", fakeDB{}, fakeEngine{})
	for _, tt := range []struct {
		path string
		want int
	}{{"/", 200}, {"/api/status", 200}, {"/assets/dashboard.css", 200}, {"/assets/dashboard.js", 200}, {"/assets/missing", 404}, {"/missing", 404}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if w.Code != tt.want {
			t.Errorf("%s: got %d; want %d", tt.path, w.Code, tt.want)
		}
	}
}

func TestDashboardAssets(t *testing.T) {
	h := Handler("<script>alert(1)</script>", fakeDB{}, fakeEngine{})
	for _, tt := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/", "text/html", "Connectivity overview"},
		{"/assets/dashboard.css", "text/css", ".summary"},
		{"/assets/dashboard.js", "text/javascript", "/api/status"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), tt.contentType) || !strings.Contains(w.Body.String(), tt.contains) {
			t.Fatalf("unexpected asset response for %s", tt.path)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("missing security or cache headers for %s", tt.path)
		}
		if tt.path == "/" && strings.Contains(w.Body.String(), "<script>alert(1)</script>") {
			t.Fatal("unsafe app title not escaped")
		}
	}
}
