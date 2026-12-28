package web

import (
	"encoding/csv"
	"fmt"
	"ncm/internal/database"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func eventFilter(r *http.Request, export bool) (database.EventFilter, error) {
	q := r.URL.Query()
	f := database.EventFilter{View: q.Get("view"), Group: q.Get("group"), Search: q.Get("search"), Type: q.Get("type"), Status: q.Get("status"), Ack: q.Get("ack"), Sort: q.Get("sort"), Dir: q.Get("dir"), Limit: 50}
	if f.View == "" {
		f.View = "active"
	}
	if len(f.Group) > 100 || len(f.Search) > 240 || len(f.Type) > 40 {
		return f, database.ErrInvalid
	}
	for key, dest := range map[string]*int64{"from": &f.From, "to": &f.To, "monitor_id": &f.MonitorID} {
		if v := q.Get(key); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				return f, database.ErrInvalid
			}
			*dest = n
		}
	}
	if f.From > 0 && f.To > 0 && f.From >= f.To {
		return f, fmt.Errorf("%w: invalid time range", database.ErrInvalid)
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10000000 {
			return f, database.ErrInvalid
		}
		f.Offset = n
	}
	if export {
		f.Limit = 10001
		f.Offset = 0
	}
	return f, nil
}
func eventStatus(e database.Event) string {
	if e.Kind == "transient" {
		return "TRANSIENT"
	}
	if e.Recovered != nil {
		return "RECOVERED"
	}
	if e.Closed != nil {
		return "CLOSED"
	}
	return "OPEN"
}
func stampCSV(ms *int64) string {
	if ms == nil {
		return ""
	}
	return time.UnixMilli(*ms).UTC().Format(time.RFC3339Nano)
}

// Protect spreadsheet software against untrusted formulas, including leading whitespace.
func csvSafe(s string) string {
	t := strings.TrimLeft(s, " \t\r\n")
	if len(t) > 0 && strings.ContainsRune("=+-@", rune(t[0])) || strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") {
		return "'" + s
	}
	return s
}
func targetCSV(e database.Event) string {
	if e.Port == 0 {
		return e.Host
	}
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}
func (a *Auth) registerIncidents(mux *http.ServeMux, app string) {
	mux.HandleFunc("GET /incidents", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = incidentPage.ExecuteTemplate(w, "incidents.html", pageFor(r, app))
	})
	mux.HandleFunc("GET /assets/incidents.css", asset("incidents.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/incidents.js", asset("incidents.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /api/incidents", func(w http.ResponseWriter, r *http.Request) {
		f, err := eventFilter(r, false)
		if err != nil {
			manageError(w, err)
			return
		}
		p, err := a.store.ListEvents(r.Context(), f)
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, p)
	})
	mux.HandleFunc("GET /api/incidents/flapping", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.store.Flapping(r.Context(), time.Now())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, rows)
	})
	mux.HandleFunc("GET /api/incidents/export", func(w http.ResponseWriter, r *http.Request) {
		f, err := eventFilter(r, true)
		if err != nil {
			manageError(w, err)
			return
		}
		p, err := a.store.ListEvents(r.Context(), f)
		if err != nil {
			manageError(w, err)
			return
		}
		if p.Total > 10000 {
			deny(w, 400, "Export exceeds 10,000 events; narrow the date range or filters")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=ncm-"+f.View+"-"+time.Now().UTC().Format("20060102")+".csv")
		c := csv.NewWriter(w)
		_ = c.Write([]string{"id", "kind", "monitor_id", "monitor", "group", "type", "target", "status", "started_utc", "recovered_utc", "closed_utc", "duration_seconds", "reason", "closure_reason", "acknowledged_utc", "acknowledged_by", "failed_checks"})
		now := time.Now().UnixMilli()
		for _, e := range p.Rows {
			end := now
			if e.Recovered != nil {
				end = *e.Recovered
			} else if e.Closed != nil {
				end = *e.Closed
			}
			if end < e.Started {
				end = e.Started
			}
			_ = c.Write([]string{strconv.FormatInt(e.ID, 10), e.Kind, strconv.FormatInt(e.MonitorID, 10), csvSafe(e.Name), csvSafe(eventGroupNames(e)), csvSafe(e.Type), csvSafe(targetCSV(e)), eventStatus(e), stampCSV(&e.Started), stampCSV(e.Recovered), stampCSV(e.Closed), fmt.Sprintf("%.3f", float64(end-e.Started)/1000), csvSafe(e.Reason), csvSafe(e.ClosureReason), stampCSV(e.Acknowledged), csvSafe(e.Actor), strconv.Itoa(e.Failures)})
		}
		c.Flush()
	})
	mux.HandleFunc("GET /api/incidents/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var before int64
		if v := r.URL.Query().Get("before"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				deny(w, 400, "Invalid note cursor")
				return
			}
			before = n
		}
		d, err := a.store.IncidentDetail(r.Context(), id, before)
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, d)
	})
	mux.HandleFunc("POST /api/incidents/{id}/ack", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var body struct{}
		if !decodeAuthJSON(w, r, &body) {
			return
		}
		u, _ := principal(r)
		if err := a.store.AcknowledgeIncident(r.Context(), id, u.Username, time.Now()); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/incidents/{id}/notes", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var body struct {
			Note string `json:"note"`
		}
		if !decodeAuthJSON(w, r, &body) {
			return
		}
		u, _ := principal(r)
		if err := a.store.AddIncidentNote(r.Context(), id, u.Username, body.Note, time.Now()); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 201, map[string]bool{"ok": true})
	})
}

// CSV keeps one row per incident, including all assigned group paths.
func eventGroupNames(e database.Event) string {
	if len(e.Groups) == 0 {
		return e.Group
	}
	names := make([]string, 0, len(e.Groups))
	for _, g := range e.Groups {
		names = append(names, g.Name)
	}
	return strings.Join(names, " | ")
}
