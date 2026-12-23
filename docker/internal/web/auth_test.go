package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ncm/internal/database"
)

func TestSecureRoutes(t *testing.T) {
	ctx := context.Background()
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
	a, err := NewAuth(s)
	if err != nil {
		t.Fatal(err)
	}
	h := SecureHandler("NCM", s, fakeEngine{}, NewManagement(s, nil), a)
	call := func(method, path string, body any, cookie *http.Cookie, csrf bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "https://192.0.2.10:8080"+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if csrf {
			r.Header.Set("X-NCM-Management", "1")
			r.Header.Set("Origin", "https://192.0.2.10:8080")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	call("GET", "/", nil, nil, false, 303)
	call("GET", "/login", nil, nil, false, 200)
	for _, asset := range []string{"/assets/sidebar.css", "/assets/sidebar.js", "/assets/ncm-icon.svg"} {
		call("GET", asset, nil, nil, false, 200)
	}

	call("GET", "/livez", nil, nil, false, 200)
	call("GET", "/api/status", nil, nil, false, 401)
	call("GET", "/healthz", nil, nil, false, 401)
	login := func(name string) *http.Cookie {
		w := call("POST", "/api/auth/login", map[string]string{"username": name, "password": "test-password-123"}, nil, true, 200)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
			t.Fatal("unsafe session cookie")
		}
		return cookies[0]
	}
	op := login("operator1")
	if op.MaxAge != 0 || !op.Expires.IsZero() {
		t.Fatalf("operator cookie should have no fixed deadline: %v", op)
	}
	w := call("GET", "/", nil, op, false, 200)
	if strings.Contains(w.Body.String(), "/manage/users") || strings.Contains(w.Body.String(), "/manage/sounds") {
		t.Fatal("admin nav visible to operator")
	}
	call("GET", "/api/status", nil, op, false, 200)
	call("GET", "/api/sounds", nil, nil, false, 401)
	call("GET", "/api/sounds", nil, op, false, 200)
	call("GET", "/api/sounds/1/audio", nil, op, false, 200)
	call("GET", "/api/sounds/2/audio", nil, op, false, 404)
	call("GET", "/manage/sounds", nil, op, false, 403)
	call("POST", "/api/admin/sounds", map[string]string{}, op, true, 403)
	call("GET", "/api/admin/users", nil, op, false, 403)
	call("GET", "/manage/monitors", nil, op, false, 403)
	call("POST", "/api/admin/groups", map[string]string{"name": "no"}, op, true, 403)
	call("POST", "/api/admin/test", map[string]string{}, op, true, 403)
	call("POST", "/api/monitors/999/test", map[string]string{}, op, true, 404)
	call("GET", "/api/incidents?view=active", nil, nil, false, 401)
	call("GET", "/incidents", nil, op, false, 200)
	mid, err := s.CreateMonitor(ctx, database.Monitor{Name: "Router", GroupName: "Default", Type: "tcp", Host: "127.0.0.1", Port: 3306, IntervalSeconds: 5, TimeoutSeconds: 2, FailureThreshold: 3, RecoveryThreshold: 2, Enabled: true, SoundName: "default", OptionsJSON: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	incident, err := s.StartIncident(ctx, mid, time.Now(), "timeout")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/incidents/%d", incident.ID)
	call("GET", "/api/incidents?view=active", nil, op, false, 200)
	w = call("GET", "/api/alerts/sound", nil, op, false, 200)
	if !strings.Contains(w.Body.String(), "Router") {
		t.Fatal("unacknowledged DOWN missing from sound alerts")
	}
	call("POST", path+"/ack", map[string]string{}, op, false, 403)
	call("POST", path+"/ack", map[string]string{}, op, true, 200)
	w = call("GET", "/api/alerts/sound", nil, op, false, 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("acknowledged incident remained eligible")
	}
	call("POST", path+"/ack", map[string]string{}, op, true, 409)
	call("POST", path+"/notes", map[string]string{"note": "Investigating"}, op, true, 201)
	call("GET", path, nil, op, false, 200)
	call("GET", "/api/incidents/export?view=active", nil, op, false, 200)
	call("GET", "/api/incidents/flapping", nil, op, false, 200)
	admin := login("admin")
	if admin.MaxAge != int(database.AdminSessionTTL/time.Second) {
		t.Fatalf("admin cookie should expire after 8h: %v", admin)
	}
	call("GET", "/manage/sounds", nil, admin, false, 200)
	audio, err := assets.ReadFile("assets/default.wav")
	if err != nil {
		t.Fatal(err)
	}
	upload := soundRequest{Name: "Database alert", Filename: "database.wav", Data: audio}
	call("POST", "/api/admin/sounds", upload, admin, false, 403)
	call("POST", "/api/admin/sounds", soundRequest{Name: "Bad audio", Filename: "bad.wav", Data: []byte("not audio")}, admin, true, 400)
	w = call("POST", "/api/admin/sounds", upload, admin, true, 201)
	var created struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID < 3 {
		t.Fatal("upload missing sound ID", err)
	}
	audioPath := fmt.Sprintf("/api/sounds/%d/audio", created.ID)
	w = call("GET", audioPath, nil, op, false, 200)
	if w.Header().Get("Content-Type") != "audio/wav" || !bytes.Equal(w.Body.Bytes(), audio) {
		t.Fatal("audio payload mismatch")
	}
	call("PUT", fmt.Sprintf("/api/admin/sounds/%d", created.ID), soundRequest{Name: "Renamed alert"}, admin, true, 200)
	call("DELETE", "/api/admin/sounds/1", map[string]string{}, admin, true, 409)
	call("DELETE", fmt.Sprintf("/api/admin/sounds/%d", created.ID), map[string]string{}, admin, true, 200)
	call("GET", audioPath, nil, op, false, 404)
	call("GET", "/manage/users", nil, admin, false, 200)
	call("GET", "/manage/audit", nil, admin, false, 200)
	call("GET", "/account", nil, admin, false, 200)
	w = call("GET", "/api/admin/users", nil, admin, false, 200)
	if strings.Contains(w.Body.String(), hash) || strings.Contains(w.Body.String(), "password_hash") {
		t.Fatal("password hash leaked")
	}
	adminUser, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	call("DELETE", fmt.Sprintf("/api/admin/users/%d", adminUser.ID), map[string]string{}, admin, true, 409)
	call("DELETE", fmt.Sprintf("/api/admin/users/%d", adminUser.ID), map[string]string{}, op, true, 403)
	call("DELETE", fmt.Sprintf("/api/admin/monitors/%d/permanent", mid), map[string]string{}, op, true, 403)
	call("DELETE", fmt.Sprintf("/api/admin/monitors/%d/permanent", mid), map[string]string{}, admin, false, 403)
	if err = s.CreateUser(ctx, "temporary", "operator", hash, false); err != nil {
		t.Fatal(err)
	}
	tmp := login("temporary")
	tempUser, err := s.UserByName(ctx, "temporary")
	if err != nil {
		t.Fatal(err)
	}
	call("DELETE", fmt.Sprintf("/api/admin/users/%d", tempUser.ID), map[string]string{}, admin, true, 200)
	call("GET", "/api/status", nil, tmp, false, 401)
	call("POST", "/api/auth/logout", nil, admin, false, 403)
	call("POST", "/api/auth/logout", map[string]string{}, op, true, 200)
	call("GET", "/api/status", nil, op, false, 401)
	call("GET", "/api/admin/audit", nil, admin, false, 200)
	r := httptest.NewRequest("GET", "http://192.0.2.10:8080/", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("insecure LAN: %d", w.Code)
	}
}
