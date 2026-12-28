package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// A completed pre-threshold failure streak is stored once, not one row per probe.
func (s *Store) RecordTransient(ctx context.Context, m Monitor, started, recovered time.Time, failures int, reason string) error {
	if failures < 1 || failures >= m.FailureThreshold {
		return fmt.Errorf("%w: transient failure count", ErrInvalid)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO transient_failures(monitor_id,started_at_ms,recovered_at_ms,failures,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port,monitor_groups_json)
        VALUES(?,?,MAX(?,?),?,?,?,?,?,?,?,?) ON CONFLICT(monitor_id,started_at_ms) DO NOTHING`,
		m.ID, started.UnixMilli(), started.UnixMilli(), recovered.UnixMilli(), failures, reason, m.Name, m.GroupName, m.Type, m.Host, m.Port, groupSnapshotJSON(m))
	return err
}

type Event struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"`
	MonitorID     int64      `json:"monitor_id"`
	Name          string     `json:"name"`
	Group         string     `json:"group"`
	Groups        []GroupRef `json:"groups,omitempty"`
	Type          string     `json:"type"`
	Host          string     `json:"host"`
	Port          int        `json:"port"`
	Started       int64      `json:"started_at_ms"`
	Recovered     *int64     `json:"recovered_at_ms"`
	Closed        *int64     `json:"closed_at_ms"`
	ClosureReason string     `json:"closure_reason"`
	Reason        string     `json:"reason"`
	Acknowledged  *int64     `json:"acknowledged_at_ms"`
	Actor         string     `json:"acknowledged_by"`
	Failures      int        `json:"failures"`
}

const eventColumns = "id,kind,monitor_id,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port,started_at_ms,recovered_at_ms,closed_at_ms,closure_reason,reason,acknowledged_at_ms,acknowledged_by,failures,monitor_groups_json"

func scanEvent(r scanner) (Event, error) {
	var e Event
	var groupData string
	err := r.Scan(&e.ID, &e.Kind, &e.MonitorID, &e.Name, &e.Group, &e.Type, &e.Host, &e.Port, &e.Started, &e.Recovered, &e.Closed, &e.ClosureReason, &e.Reason, &e.Acknowledged, &e.Actor, &e.Failures, &groupData)
	if err == nil {
		err = json.Unmarshal([]byte(groupData), &e.Groups)
	}
	return e, err
}

type EventFilter struct {
	View, Group, Search, Type, Status, Ack string
	Sort, Dir                              string
	MonitorID, From, To                    int64
	Limit, Offset                          int
}
type EventPage struct {
	Rows         []Event `json:"rows"`
	Total        int     `json:"total"`
	Acknowledged int     `json:"acknowledged"`
}

func eventWhere(f EventFilter) (string, []any, error) {
	w := []string{}
	a := []any{}
	switch f.View {
	case "active":
		w = append(w, "kind='incident' AND recovered_at_ms IS NULL AND closed_at_ms IS NULL")
	case "history":
		w = append(w, "kind='incident' AND (recovered_at_ms IS NOT NULL OR closed_at_ms IS NOT NULL)")
	case "transient":
		w = append(w, "kind='transient'")
	default:
		return "", nil, fmt.Errorf("%w: invalid event view", ErrInvalid)
	}
	if f.Group != "" {
		w = append(w, "(monitor_group=? OR EXISTS(SELECT 1 FROM json_each(monitor_groups_json) WHERE json_extract(value,'$.name')=? OR json_extract(value,'$.parent_name')=?))")
		a = append(a, f.Group, f.Group, f.Group)
	}
	if f.Type != "" {
		w = append(w, "monitor_type=?")
		a = append(a, f.Type)
	}
	if f.Search != "" {
		w = append(w, "(instr(lower(monitor_name),lower(?))>0 OR instr(lower(monitor_host),lower(?))>0)")
		a = append(a, f.Search, f.Search)
	}
	if f.MonitorID > 0 {
		w = append(w, "monitor_id=?")
		a = append(a, f.MonitorID)
	}
	if f.From > 0 {
		w = append(w, "started_at_ms>=?")
		a = append(a, f.From)
	}
	if f.To > 0 {
		w = append(w, "started_at_ms<?")
		a = append(a, f.To)
	}
	switch f.Status {
	case "":
	case "recovered":
		w = append(w, "recovered_at_ms IS NOT NULL")
	case "closed":
		w = append(w, "closed_at_ms IS NOT NULL")
	default:
		return "", nil, fmt.Errorf("%w: invalid event status", ErrInvalid)
	}
	switch f.Ack {
	case "":
	case "yes":
		w = append(w, "acknowledged_at_ms IS NOT NULL")
	case "no":
		w = append(w, "acknowledged_at_ms IS NULL")
	default:
		return "", nil, fmt.Errorf("%w: invalid acknowledgment filter", ErrInvalid)
	}
	return strings.Join(w, " AND "), a, nil
}

// Only whitelisted SQL expressions may be used for ordering. Null end times
// are placed last for both directions; ID provides a deterministic tie-break.
func eventOrder(f EventFilter) (string, error) {
	fields := map[string]string{
		"id": "id", "name": "monitor_name COLLATE NOCASE",
		"status":  "CASE WHEN kind='transient' THEN 'TRANSIENT' WHEN recovered_at_ms IS NOT NULL THEN 'RECOVERED' WHEN closed_at_ms IS NOT NULL THEN 'CLOSED' ELSE 'OPEN' END",
		"started": "started_at_ms", "ended": "COALESCE(recovered_at_ms,closed_at_ms)",
		"duration": "(COALESCE(recovered_at_ms,closed_at_ms,CAST(strftime('%s','now') AS INTEGER)*1000)-started_at_ms)",
		"ack":      "(acknowledged_at_ms IS NULL)", "reason": "reason COLLATE NOCASE", "failures": "failures",
	}
	key, dir := f.Sort, f.Dir
	if key == "" {
		key = "started"
	}
	if dir == "" {
		dir = "desc"
	}
	expr, ok := fields[key]
	if !ok || (dir != "asc" && dir != "desc") {
		return "", fmt.Errorf("%w: invalid event sort", ErrInvalid)
	}
	prefix := ""
	if key == "ended" {
		prefix = "(COALESCE(recovered_at_ms,closed_at_ms) IS NULL) ASC,"
	}
	if key == "id" {
		return expr + " " + dir, nil
	}
	return prefix + expr + " " + dir + ",id DESC", nil
}

func (s *Store) ListEvents(ctx context.Context, f EventFilter) (EventPage, error) {
	p := EventPage{Rows: []Event{}}
	where, args, err := eventWhere(f)
	if err != nil {
		return p, err
	}
	if f.View != "active" && s.historyDays > 0 {
		where += " AND COALESCE(recovered_at_ms,closed_at_ms)>=?"
		args = append(args, s.historyCutoff(time.Now()))
	}
	if f.Limit < 1 || f.Limit > 10001 || f.Offset < 0 {
		return p, fmt.Errorf("%w: invalid pagination", ErrInvalid)
	}
	order, err := eventOrder(f)
	if err != nil {
		return p, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(acknowledged_at_ms IS NOT NULL),0) FROM connectivity_events WHERE "+where, args...).Scan(&p.Total, &p.Acknowledged); err != nil {
		return p, err
	}
	q := "SELECT " + eventColumns + " FROM connectivity_events WHERE " + where + " ORDER BY " + order + " LIMIT ? OFFSET ?"
	rows, err := tx.QueryContext(ctx, q, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			rows.Close()
			return p, err
		}
		p.Rows = append(p.Rows, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}
func (s *Store) AcknowledgeIncident(ctx context.Context, id int64, actor string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE incidents SET acknowledged_at_ms=MAX(started_at_ms,?),acknowledged_by=?
        WHERE id=? AND acknowledged_at_ms IS NULL AND recovered_at_ms IS NULL AND closed_at_ms IS NULL`, now.UnixMilli(), actor, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	var ack *int64
	err = s.db.QueryRowContext(ctx, "SELECT acknowledged_at_ms FROM incidents WHERE id=?", id).Scan(&ack)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if ack != nil {
		return fmt.Errorf("%w: already acknowledged", ErrConflict)
	}
	return fmt.Errorf("%w: incident is no longer active", ErrConflict)
}

type IncidentNote struct {
	ID      int64  `json:"id"`
	Created int64  `json:"created_at_ms"`
	Actor   string `json:"actor"`
	Note    string `json:"note"`
}
type IncidentDetail struct {
	Event Event          `json:"event"`
	Notes []IncidentNote `json:"notes"`
	More  bool           `json:"more"`
}

func (s *Store) IncidentDetail(ctx context.Context, id, before int64) (IncidentDetail, error) {
	d := IncidentDetail{Notes: []IncidentNote{}}
	e, err := scanEvent(s.db.QueryRowContext(ctx, "SELECT "+eventColumns+" FROM connectivity_events WHERE kind='incident' AND id=? AND (COALESCE(recovered_at_ms,closed_at_ms) IS NULL OR COALESCE(recovered_at_ms,closed_at_ms)>=?)", id, s.historyCutoff(time.Now())))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Event = e
	rows, err := s.db.QueryContext(ctx, "SELECT id,created_at_ms,actor,note FROM incident_notes WHERE incident_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT 101", id, before, before)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var n IncidentNote
		if err = rows.Scan(&n.ID, &n.Created, &n.Actor, &n.Note); err != nil {
			return d, err
		}
		d.Notes = append(d.Notes, n)
	}
	if len(d.Notes) > 100 {
		d.Notes = d.Notes[:100]
		d.More = true
	}
	return d, rows.Err()
}
func (s *Store) AddIncidentNote(ctx context.Context, id int64, actor, note string, now time.Time) error {
	note = strings.TrimSpace(note)
	if !utf8.ValidString(note) || utf8.RuneCountInString(note) < 1 || utf8.RuneCountInString(note) > 2000 {
		return fmt.Errorf("%w: note must contain 1–2000 characters", ErrInvalid)
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO incident_notes(incident_id,created_at_ms,actor,note)
        SELECT id,?,?,? FROM incidents WHERE id=? AND (COALESCE(recovered_at_ms,closed_at_ms) IS NULL OR COALESCE(recovered_at_ms,closed_at_ms)>=?)`, now.UnixMilli(), actor, note, id, s.historyCutoff(now))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

const FlapWindow = 10 * time.Minute
const FlapThreshold = 3

type FlappingMonitor struct {
	MonitorID    int64      `json:"monitor_id"`
	Name         string     `json:"name"`
	Group        string     `json:"group"`
	Groups       []GroupRef `json:"groups,omitempty"`
	Type         string     `json:"type"`
	Host         string     `json:"host"`
	Port         int        `json:"port"`
	Episodes     int        `json:"episodes"`
	Transients   int        `json:"transients"`
	Incidents    int        `json:"incidents"`
	LastRecovery int64      `json:"last_recovery_ms"`
}

// Flapping is a rolling indicator, based on completed episodes, excluding administrative closures.
// Only the current enabled endpoint is matched (host/type/port).
func (s *Store) Flapping(ctx context.Context, now time.Time) ([]FlappingMonitor, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.id,m.name,m.group_name,m.type,m.host,m.port,COUNT(*),
        SUM(e.kind='transient'),SUM(e.kind='incident'),MAX(e.recovered_at_ms),`+strings.ReplaceAll(groupJSON, "monitors.id", "m.id")+`
        FROM connectivity_events e JOIN monitors m ON m.id=e.monitor_id
        AND m.host=e.monitor_host AND m.port=e.monitor_port AND m.type=e.monitor_type
        WHERE m.enabled=1 AND m.archived_at_ms IS NULL AND e.closed_at_ms IS NULL
        AND e.recovered_at_ms>=? AND e.recovered_at_ms<=?
        GROUP BY m.id HAVING COUNT(*)>=? ORDER BY COUNT(*) DESC,m.id`,
		now.Add(-FlapWindow).UnixMilli(), now.UnixMilli(), FlapThreshold)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FlappingMonitor{}
	for rows.Next() {
		var f FlappingMonitor
		var groupData string
		if err = rows.Scan(&f.MonitorID, &f.Name, &f.Group, &f.Type, &f.Host, &f.Port, &f.Episodes, &f.Transients, &f.Incidents, &f.LastRecovery, &groupData); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(groupData), &f.Groups); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
