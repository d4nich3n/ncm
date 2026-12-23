ALTER TABLE incidents ADD COLUMN acknowledged_at_ms INTEGER;
ALTER TABLE incidents ADD COLUMN acknowledged_by TEXT NOT NULL DEFAULT '';
CREATE TABLE incident_notes (
    id INTEGER PRIMARY KEY,
    incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE RESTRICT,
    created_at_ms INTEGER NOT NULL,
    actor TEXT NOT NULL,
    note TEXT NOT NULL CHECK(length(trim(note)) BETWEEN 1 AND 2000)
);
CREATE INDEX incident_notes_incident ON incident_notes(incident_id,id);
CREATE TABLE transient_failures (
    id INTEGER PRIMARY KEY,
    monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE RESTRICT,
    started_at_ms INTEGER NOT NULL,
    recovered_at_ms INTEGER NOT NULL CHECK(recovered_at_ms >= started_at_ms),
    failures INTEGER NOT NULL CHECK(failures > 0),
    reason TEXT NOT NULL,
    monitor_name TEXT NOT NULL,
    monitor_group TEXT NOT NULL,
    monitor_type TEXT NOT NULL,
    monitor_host TEXT NOT NULL,
    monitor_port INTEGER NOT NULL,
    UNIQUE(monitor_id,started_at_ms)
);
CREATE INDEX transient_recovery ON transient_failures(recovered_at_ms,monitor_id);
CREATE INDEX incidents_recovery ON incidents(recovered_at_ms,monitor_id);
CREATE INDEX incidents_started ON incidents(started_at_ms DESC);
CREATE VIEW connectivity_events AS
    SELECT id, 'incident' AS kind, monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, closed_at_ms, closure_reason, reason, acknowledged_at_ms,
        acknowledged_by, 0 AS failures FROM incidents
    UNION ALL
    SELECT id, 'transient', monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, NULL, '', reason, NULL, '', failures FROM transient_failures;
