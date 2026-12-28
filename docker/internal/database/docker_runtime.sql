-- Memory-only runtime schema. All these objects belong to the attached database.
ATTACH DATABASE ':memory:' AS runtime;
PRAGMA temp_store=MEMORY;
CREATE TABLE runtime.sessions (
    token_hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL,
    created_at_ms INTEGER NOT NULL,
    last_seen_ms INTEGER NOT NULL,
    expires_at_ms INTEGER NOT NULL
);
CREATE TABLE runtime.audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp_ms INTEGER NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    target TEXT NOT NULL,
    outcome TEXT NOT NULL,
    remote_ip TEXT NOT NULL
);
CREATE TABLE runtime.incidents (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id INTEGER NOT NULL,
    started_at_ms INTEGER NOT NULL,
    recovered_at_ms INTEGER,
    reason TEXT NOT NULL, closed_at_ms INTEGER, closure_reason TEXT NOT NULL DEFAULT '', monitor_name TEXT NOT NULL DEFAULT '', monitor_group TEXT NOT NULL DEFAULT '', monitor_groups_json TEXT NOT NULL DEFAULT '[]', monitor_type TEXT NOT NULL DEFAULT '', monitor_host TEXT NOT NULL DEFAULT '', monitor_port INTEGER NOT NULL DEFAULT 0, acknowledged_at_ms INTEGER, acknowledged_by TEXT NOT NULL DEFAULT '',
    CHECK(recovered_at_ms IS NULL OR recovered_at_ms >= started_at_ms)
);
CREATE TABLE runtime.incident_notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    incident_id INTEGER NOT NULL REFERENCES "incidents"(id) ON DELETE CASCADE,
    created_at_ms INTEGER NOT NULL,
    actor TEXT NOT NULL,
    note TEXT NOT NULL CHECK(length(trim(note)) BETWEEN 1 AND 2000)
);
CREATE TABLE runtime.transient_failures (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id INTEGER NOT NULL,
    started_at_ms INTEGER NOT NULL,
    recovered_at_ms INTEGER NOT NULL CHECK(recovered_at_ms >= started_at_ms),
    failures INTEGER NOT NULL CHECK(failures > 0),
    reason TEXT NOT NULL,
    monitor_name TEXT NOT NULL,
    monitor_group TEXT NOT NULL,
 monitor_groups_json TEXT NOT NULL DEFAULT '[]',
    monitor_type TEXT NOT NULL,
    monitor_host TEXT NOT NULL,
    monitor_port INTEGER NOT NULL,
    UNIQUE(monitor_id,started_at_ms)
);
CREATE INDEX runtime.incidents_by_monitor
    ON incidents(monitor_id, started_at_ms DESC);
CREATE UNIQUE INDEX runtime.one_open_incident_per_monitor ON incidents(monitor_id)
    WHERE recovered_at_ms IS NULL AND closed_at_ms IS NULL;
CREATE INDEX runtime.sessions_user ON sessions(user_id);
CREATE INDEX runtime.sessions_expiry ON sessions(expires_at_ms);
CREATE INDEX runtime.incident_notes_incident ON incident_notes(incident_id,id);
CREATE INDEX runtime.transient_recovery ON transient_failures(recovered_at_ms,monitor_id);
CREATE INDEX runtime.incidents_recovery ON incidents(recovered_at_ms,monitor_id);
CREATE INDEX runtime.incidents_started ON incidents(started_at_ms DESC);
CREATE VIEW runtime.connectivity_events AS
    SELECT id, 'incident' AS kind, monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, closed_at_ms, closure_reason, reason, acknowledged_at_ms,
        acknowledged_by, 0 AS failures, monitor_groups_json FROM incidents
    UNION ALL
    SELECT id, 'transient', monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, NULL, '', reason, NULL, '', failures, monitor_groups_json FROM transient_failures;
CREATE INDEX runtime.incident_completion ON incidents(COALESCE(recovered_at_ms,closed_at_ms));
CREATE INDEX runtime.audit_log_time ON audit_log(timestamp_ms);

CREATE TEMP TRIGGER docker_monitor_protect_open BEFORE DELETE ON main.monitors
WHEN EXISTS(SELECT 1 FROM runtime.incidents WHERE monitor_id=OLD.id AND recovered_at_ms IS NULL AND closed_at_ms IS NULL)
BEGIN SELECT RAISE(ABORT,'close active incident before deleting monitor'); END;
CREATE TEMP TRIGGER docker_incident_live BEFORE INSERT ON runtime.incidents
WHEN NOT EXISTS(SELECT 1 FROM main.monitors WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'monitor not configured'); END;
CREATE TEMP TRIGGER docker_transient_live BEFORE INSERT ON runtime.transient_failures
WHEN NOT EXISTS(SELECT 1 FROM main.monitors WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'monitor not configured'); END;
CREATE TEMP TRIGGER docker_incident_identity_update BEFORE UPDATE OF monitor_id ON runtime.incidents
WHEN NOT EXISTS(SELECT 1 FROM main.monitor_identities WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'unknown monitor identity'); END;
CREATE TEMP TRIGGER docker_transient_identity_update BEFORE UPDATE OF monitor_id ON runtime.transient_failures
WHEN NOT EXISTS(SELECT 1 FROM main.monitor_identities WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'unknown monitor identity'); END;
CREATE TEMP TRIGGER docker_identity_protect BEFORE DELETE ON main.monitor_identities
WHEN EXISTS(SELECT 1 FROM runtime.incidents WHERE monitor_id=OLD.id) OR EXISTS(SELECT 1 FROM runtime.transient_failures WHERE monitor_id=OLD.id) OR EXISTS(SELECT 1 FROM main.monitors WHERE id=OLD.id)
BEGIN SELECT RAISE(ABORT,'monitor identity in use'); END;
CREATE TEMP TRIGGER docker_session_user_insert BEFORE INSERT ON runtime.sessions
WHEN NOT EXISTS(SELECT 1 FROM main.users WHERE id=NEW.user_id)
BEGIN SELECT RAISE(ABORT,'unknown session user'); END;
CREATE TEMP TRIGGER docker_session_user_update BEFORE UPDATE OF user_id ON runtime.sessions
WHEN NOT EXISTS(SELECT 1 FROM main.users WHERE id=NEW.user_id)
BEGIN SELECT RAISE(ABORT,'unknown session user'); END;
CREATE TEMP TRIGGER docker_user_session_cleanup AFTER DELETE ON main.users
BEGIN DELETE FROM sessions WHERE user_id=OLD.id; END;
