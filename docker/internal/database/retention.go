package database

import (
	"context"
	"fmt"
	"time"
)

type RetentionResult struct {
	Incidents  int64
	Transients int64
	Notes      int64
	Audit      int64
}

// ConfigureRetention is called once before starting workers or serving HTTP.
func (s *Store) ConfigureRetention(historyDays, auditDays int) error {
	if historyDays < 1 || historyDays > 3650 || auditDays < 1 || auditDays > 3650 {
		return fmt.Errorf("%w: retention days must be 1..3650", ErrInvalid)
	}
	s.historyDays, s.auditDays = historyDays, auditDays
	return nil
}
func cutoff(now time.Time, days int) int64 {
	return now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
}
func (s *Store) historyCutoff(now time.Time) int64 {
	if s.historyDays == 0 {
		return 0
	} // unconfigured store (setup and unit tests)
	return cutoff(now, s.historyDays)
}
func (s *Store) auditCutoff(now time.Time) int64 {
	if s.auditDays == 0 {
		return 0
	}
	return cutoff(now, s.auditDays)
}

// PurgeHistory never deletes active incidents. Administrative closures and
// recovered incidents expire from the completion time, as do transients.
// Notes follow their parent incident. Both retention periods are independent.
func (s *Store) PurgeHistory(ctx context.Context, now time.Time) (RetentionResult, error) {
	var out RetentionResult
	if s.historyDays < 1 || s.auditDays < 1 {
		return out, fmt.Errorf("%w: retention must be configured", ErrInvalid)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	history, audit := s.historyCutoff(now), s.auditCutoff(now)
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM incident_notes WHERE incident_id IN
        (SELECT id FROM incidents WHERE COALESCE(recovered_at_ms,closed_at_ms) < ?)`, history).Scan(&out.Notes); err != nil {
		return out, err
	}
	queries := []struct {
		sql    string
		before int64
		count  *int64
	}{
		{"DELETE FROM incidents WHERE COALESCE(recovered_at_ms,closed_at_ms) < ?", history, &out.Incidents},
		{"DELETE FROM transient_failures WHERE recovered_at_ms < ?", history, &out.Transients},
		{"DELETE FROM audit_log WHERE timestamp_ms < ?", audit, &out.Audit},
	}
	for _, q := range queries {
		r, e := tx.ExecContext(ctx, q.sql, q.before)
		if e != nil {
			return out, e
		}
		if *q.count, e = r.RowsAffected(); e != nil {
			return out, e
		}
	}
	if err = tx.Commit(); err != nil {
		return RetentionResult{}, err
	}
	return out, nil
}
