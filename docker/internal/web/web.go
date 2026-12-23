package web

import (
	"context"
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"time"

	"ncm/internal/monitor"
)

const Version = "0.10.3-docker.1"

type databaseHealth interface {
	Ping(context.Context) error
}

type statusSource interface {
	Snapshot() []monitor.Status
}

//go:embed assets/index.html assets/dashboard.css assets/dashboard.js assets/manage.html assets/manage.css assets/manage-model.js assets/manage.js assets/auth.html assets/auth.css assets/auth.js assets/incidents.html assets/incidents.css assets/incidents.js assets/sidebar.css assets/sidebar.js assets/ncm-icon.svg assets/sounds.html assets/sounds.css assets/sounds.js assets/alert-model.js assets/alerts.js assets/default.wav assets/table-sort.js assets/tables.css
var assets embed.FS

var incidentPage = template.Must(template.ParseFS(assets, "assets/incidents.html"))

var home = template.Must(template.ParseFS(assets, "assets/index.html"))
var authPage = template.Must(template.ParseFS(assets, "assets/auth.html"))

func renderAuthPage(w http.ResponseWriter, r *http.Request, name, page string) {
	d := pageFor(r, name)
	d.Page = page
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = authPage.ExecuteTemplate(w, "auth.html", d)
}

var manage = template.Must(template.ParseFS(assets, "assets/manage.html"))

type pageData struct {
	Name          string
	Version       string
	UserName      string
	Role          string
	IsAdmin       bool
	Authenticated bool
	Page          string
}

func asset(name, contentType string) http.HandlerFunc {
	data, err := assets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func Handler(appName string, db databaseHealth, engine statusSource, management ...*Management) http.Handler {
	return buildHandler(appName, db, engine, nil, management...)
}

func SecureHandler(appName string, db databaseHealth, engine statusSource, management *Management, auth *Auth) http.Handler {
	if auth == nil || management == nil {
		panic("authentication and management required")
	}
	return buildHandler(appName, db, engine, auth, management)
}

func pageFor(r *http.Request, name string) pageData {
	u, ok := principal(r)
	return pageData{Name: name, Version: Version, UserName: u.Username, Role: u.Role, IsAdmin: !ok || u.Role == "admin", Authenticated: ok}
}

func buildHandler(appName string, db databaseHealth, engine statusSource, auth *Auth, management ...*Management) http.Handler {
	mux := http.NewServeMux()
	if auth != nil {
		auth.register(mux, appName)
		auth.registerIncidents(mux, appName)
		auth.registerSounds(mux, appName)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = home.ExecuteTemplate(w, "index.html", pageFor(r, appName))
	})
	mux.HandleFunc("GET /assets/table-sort.js", asset("table-sort.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /assets/tables.css", asset("tables.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/sounds.css", asset("sounds.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/sounds.js", asset("sounds.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /assets/alert-model.js", asset("alert-model.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /assets/alerts.js", asset("alerts.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /assets/default.wav", asset("default.wav", "audio/wav"))
	mux.HandleFunc("GET /assets/sidebar.css", asset("sidebar.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/sidebar.js", asset("sidebar.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /assets/ncm-icon.svg", asset("ncm-icon.svg", "image/svg+xml"))
	mux.HandleFunc("GET /assets/dashboard.css", asset("dashboard.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/dashboard.js", asset("dashboard.js", "text/javascript; charset=utf-8"))
	if len(management) > 0 && management[0] != nil {
		page := func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_ = manage.ExecuteTemplate(w, "manage.html", pageFor(r, appName))
		}
		mux.HandleFunc("GET /manage/monitors", page)
		mux.HandleFunc("GET /manage/groups", page)
		mux.HandleFunc("GET /assets/manage.css", asset("manage.css", "text/css; charset=utf-8"))
		mux.HandleFunc("GET /assets/manage-model.js", asset("manage-model.js", "text/javascript; charset=utf-8"))
		mux.HandleFunc("GET /assets/manage.js", asset("manage.js", "text/javascript; charset=utf-8"))
		management[0].register(mux, auth != nil)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		result := "ok"
		dbStatus := "ok"
		code := http.StatusOK
		if err := db.Ping(ctx); err != nil {
			result = "degraded"
			dbStatus = "error"
			code = http.StatusServiceUnavailable
		}
		writeJSON(w, code, struct {
			Status       string `json:"status"`
			Version      string `json:"version"`
			Database     string `json:"database"`
			Monitoring   string `json:"monitoring"`
			MonitorCount int    `json:"monitor_count"`
		}{result, Version, dbStatus, "running", len(engine.Snapshot())})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, engine.Snapshot())
	})
	var handler http.Handler = mux
	if auth != nil {
		handler = auth.protect(mux)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; media-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		handler.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}
