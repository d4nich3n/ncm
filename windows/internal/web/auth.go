package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"ncm/internal/database"
)

type principalKey struct{}

func principal(r *http.Request) (database.User, bool) {
	u, ok := r.Context().Value(principalKey{}).(database.User)
	return u, ok
}
func HashPassword(password string) (string, error) {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 12 || len(password) > 72 {
		return "", fmt.Errorf("%w: password must be at least 12 characters and at most 72 bytes", database.ErrInvalid)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(h), err
}

type attempts struct {
	count int
	until time.Time
}
type Auth struct {
	store     *database.Store
	dummyHash string
	mu        sync.Mutex
	attempts  map[string]attempts
	slots     chan struct{}
}

func NewAuth(store *database.Store) (*Auth, error) {
	dummy, err := HashPassword("unused-dummy-password-8!")
	if err != nil {
		return nil, err
	}
	return &Auth{store: store, dummyHash: dummy, attempts: map[string]attempts{}, slots: make(chan struct{}, 2)}, nil
}
func remoteIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	return h
}
func (a *Auth) allowAttempt(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.attempts {
		if now.After(v.until) {
			delete(a.attempts, k)
		}
	}
	v, ok := a.attempts[ip]
	if !ok {
		if len(a.attempts) >= 4096 {
			return false
		}
		v = attempts{until: now.Add(5 * time.Minute)}
	}
	if v.count >= 10 {
		return false
	}
	v.count++
	a.attempts[ip] = v
	return true
}
func (a *Auth) audit(r *http.Request, actor, action, target, outcome string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := a.store.RecordAudit(ctx, database.AuditEvent{Actor: actor, Action: action, Target: target, Outcome: outcome, RemoteIP: remoteIP(r)}); err != nil {
		log.Printf("audit persistence failed: %v", err)
	}
}
func tokenDigest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

const sessionCookie = "ncm_session"

func cookieToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 43 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(b) != 32 {
		return ""
	}
	return tokenDigest(c.Value)
}
func setSession(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func deny(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	if !mutationAllowed(r) {
		deny(w, 403, "Same-origin JSON request required")
		return
	}
	if !a.allowAttempt(remoteIP(r)) {
		deny(w, 429, "Too many login attempts. Try again in five minutes.")
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		deny(w, 429, "Authentication busy; try again.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	// Use generic errors for malformed credentials; never echo password/parser text.
	if !decodeAuthJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Username)
	u, err := a.store.UserByName(r.Context(), name)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		deny(w, 503, "Authentication unavailable")
		return
	}
	hash := a.dummyHash
	if err == nil && u.Enabled {
		hash = u.PasswordHash
	}
	valid := len(req.Password) <= 72 && bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) == nil
	if !valid || err != nil || !u.Enabled {
		a.audit(r, database.AuditUsername(name), "login", "session", "denied")
		deny(w, 401, "Invalid username or password")
		return
	}
	var raw [32]byte
	if _, err = rand.Read(raw[:]); err != nil {
		deny(w, 503, "Authentication unavailable")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	// Revoke previous browser session on successful login.
	if old := cookieToken(r); old != "" {
		if err = a.store.DeleteSession(r.Context(), old); err != nil {
			deny(w, 503, "Authentication unavailable")
			return
		}
	}
	if err = a.store.CreateSession(r.Context(), tokenDigest(token), u, time.Now()); err != nil {
		deny(w, 503, "Authentication unavailable")
		return
	}
	// Operators get a browser-session cookie with no fixed Max-Age, so
	// background tabs and long-running NOC displays can remain signed in.
	maxAge := 0
	if u.Role == "admin" {
		maxAge = int(database.AdminSessionTTL / time.Second)
	}
	setSession(w, r, token, maxAge)
	a.audit(r, u.Username, "login", "session", "success")
	writeJSON(w, 200, map[string]any{"username": u.Username, "role": u.Role})
}
func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	u, _ := principal(r)
	if err := a.store.DeleteSession(r.Context(), cookieToken(r)); err != nil {
		deny(w, 503, "Logout unavailable; retry")
		return
	}
	setSession(w, r, "", -1)
	a.audit(r, u.Username, "logout", "session", "success")
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (a *Auth) password(w http.ResponseWriter, r *http.Request) {
	u, _ := principal(r)
	var req struct {
		Current  string `json:"current_password"`
		Password string `json:"password"`
	}
	if !decodeAuthJSON(w, r, &req) {
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		deny(w, 429, "Authentication busy; try again.")
		return
	}
	if len(req.Current) > 72 || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Current)) != nil {
		deny(w, 403, "Current password is incorrect")
		return
	}
	h, err := HashPassword(req.Password)
	if err != nil {
		manageError(w, err)
		return
	}
	if err = a.store.ChangePassword(r.Context(), u.ID, u.PasswordHash, h); err != nil {
		manageError(w, err)
		return
	}
	setSession(w, r, "", -1)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (a *Auth) register(mux *http.ServeMux, app string) {
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { renderAuthPage(w, r, app, "login") })
	mux.HandleFunc("GET /account", func(w http.ResponseWriter, r *http.Request) { renderAuthPage(w, r, app, "account") })
	mux.HandleFunc("GET /manage/users", func(w http.ResponseWriter, r *http.Request) { renderAuthPage(w, r, app, "users") })
	mux.HandleFunc("GET /manage/audit", func(w http.ResponseWriter, r *http.Request) { renderAuthPage(w, r, app, "audit") })
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.HandleFunc("POST /api/auth/password", a.password)
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) { u, _ := principal(r); writeJSON(w, 200, u) })
	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		users, err := a.store.ListUsers(r.Context())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, users)
	})
	mux.HandleFunc("POST /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Role     string `json:"role"`
			Password string `json:"password"`
		}
		if !decodeAuthJSON(w, r, &req) {
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		if err := database.ValidateUser(req.Username, req.Role); err != nil {
			manageError(w, err)
			return
		}
		select {
		case a.slots <- struct{}{}:
			defer func() { <-a.slots }()
		default:
			deny(w, 429, "Authentication busy; try again.")
			return
		}
		h, err := HashPassword(req.Password)
		if err != nil {
			manageError(w, err)
			return
		}
		if err = a.store.CreateUser(r.Context(), req.Username, req.Role, h, false); err != nil {
			manageError(w, err)
			return
		}
		u, _ := principal(r)
		a.audit(r, u.Username, "create_user", req.Username, "success")
		writeJSON(w, 201, map[string]bool{"ok": true})
	})
	mux.HandleFunc("PUT /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var req struct {
			Role     string `json:"role"`
			Enabled  *bool  `json:"enabled"`
			Password string `json:"password"`
		}
		if !decodeAuthJSON(w, r, &req) {
			return
		}
		if req.Enabled == nil {
			deny(w, 400, "enabled is required")
			return
		}
		var h string
		var err error
		if req.Password != "" {
			select {
			case a.slots <- struct{}{}:
				defer func() { <-a.slots }()
			default:
				deny(w, 429, "Authentication busy; try again.")
				return
			}
			h, err = HashPassword(req.Password)
			if err != nil {
				manageError(w, err)
				return
			}
		}
		u, _ := principal(r)
		if err = a.store.UpdateUser(r.Context(), id, u.ID, req.Role, *req.Enabled, h); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		u, ok := principal(r)
		if !ok || u.Role != "admin" {
			deny(w, 403, "Administrator role required")
			return
		}
		if err := a.store.DeleteUser(r.Context(), id, u.ID); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/admin/audit", func(w http.ResponseWriter, r *http.Request) {
		var before int64
		if v := r.URL.Query().Get("before"); v != "" {
			var err error
			before, err = strconv.ParseInt(v, 10, 64)
			if err != nil || before < 1 {
				deny(w, 400, "Invalid audit cursor")
				return
			}
		}
		rows, err := a.store.AuditEvents(r.Context(), before)
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, rows)
	})
	mux.HandleFunc("GET /api/admin/audit/page", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var offset int
		var anchor int64
		var err error
		if v := q.Get("offset"); v != "" {
			offset, err = strconv.Atoi(v)
			if err != nil {
				deny(w, 400, "Invalid audit offset")
				return
			}
		}
		if v := q.Get("anchor"); v != "" {
			anchor, err = strconv.ParseInt(v, 10, 64)
			if err != nil {
				deny(w, 400, "Invalid audit anchor")
				return
			}
		}
		page, err := a.store.SortedAuditEvents(r.Context(), q.Get("sort"), q.Get("dir"), offset, anchor)
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, page)
	})
	mux.HandleFunc("GET /assets/auth.css", asset("auth.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/auth.js", asset("auth.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
}

type captureStatus struct {
	http.ResponseWriter
	status int
}

func (w *captureStatus) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *captureStatus) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func auditPath(path string) string {
	if len(path) > 160 {
		return "(unrecognized route)"
	}
	// Store fixed route segments and numeric record IDs only, never arbitrary text.
	for _, p := range strings.Split(strings.Trim(path, "/"), "/") {
		switch p {
		case "api", "admin", "auth", "monitors", "groups", "users", "reload", "enabled", "restore", "permanent", "test", "password", "logout", "incidents", "ack", "notes", "sounds":
			continue
		}
		if _, err := strconv.ParseInt(p, 10, 64); err != nil {
			return "(unrecognized route)"
		}
	}
	return path
}
func (a *Auth) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.TLS == nil && !localManagement(r) {
			deny(w, 403, "HTTPS required")
			return
		}
		p := r.URL.Path
		if strings.HasPrefix(p, "/assets/") || p == "/login" || p == "/api/auth/login" || p == "/livez" {
			next.ServeHTTP(w, r)
			return
		}
		token := cookieToken(r)
		var u database.User
		var err error
		if token != "" {
			u, err = a.store.SessionUser(r.Context(), token, time.Now())
		} else {
			err = database.ErrNotFound
		}
		if err != nil {
			if !errors.Is(err, database.ErrNotFound) {
				deny(w, 503, "Session service unavailable")
				return
			}
			if strings.HasPrefix(p, "/api/") || p == "/healthz" {
				deny(w, 401, "Sign in required")
			} else {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			}
			return
		}
		admin := strings.HasPrefix(p, "/manage/") || strings.HasPrefix(p, "/api/admin/") || p == "/manage" || p == "/api/admin"
		if admin && u.Role != "admin" {
			if r.Method != "GET" && r.Method != "HEAD" {
				a.audit(r, u.Username, r.Method, auditPath(p), "denied: role")
			}
			deny(w, 403, "Administrator role required")
			return
		}
		if !mutationAllowed(r) {
			a.audit(r, u.Username, r.Method, auditPath(p), "denied: origin or request header")
			deny(w, 403, "Same-origin JSON request required")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, u))
		// Audit state changes and manual checks; bodies, cookies and probe payloads are excluded.
		if r.Method != "GET" && r.Method != "HEAD" && p != "/api/auth/logout" {
			c := &captureStatus{ResponseWriter: w}
			next.ServeHTTP(c, r)
			if c.status == 0 {
				c.status = 200
			}
			a.audit(r, u.Username, r.Method, auditPath(p), fmt.Sprintf("HTTP %d", c.status))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeAuthJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		deny(w, 400, "Invalid JSON request")
		return false
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		deny(w, 400, "Invalid JSON request")
		return false
	}
	return true
}
