-- v7: retain immutable monitor identities after deleting the configuration.

-- Rebuild using new tables while foreign_keys remain enabled. AUTOINCREMENT

-- stops stale UI IDs and audit cursors from referring to newly inserted rows.

CREATE TABLE monitor_identities (id INTEGER PRIMARY KEY);

INSERT INTO monitor_identities(id) SELECT id FROM monitors;

DROP VIEW connectivity_events;

DROP TRIGGER monitors_group_insert;

DROP TRIGGER monitors_group_update;

DROP TRIGGER groups_protect_delete;

DROP TRIGGER groups_protect_rename;

DROP TRIGGER groups_cascade_rename;

DROP TRIGGER monitors_sound_insert;

DROP TRIGGER monitors_sound_update;

DROP TRIGGER sounds_protect_delete;

CREATE TABLE monitor_groups_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE CHECK(length(trim(name)) > 0)
);

INSERT INTO monitor_groups_v7(id, name) SELECT id, name FROM monitor_groups;

CREATE TABLE monitors_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE CHECK(length(trim(name)) > 0),
    group_name TEXT NOT NULL DEFAULT 'Default',
    type TEXT NOT NULL DEFAULT 'tcp',
    host TEXT NOT NULL CHECK(length(trim(host)) > 0),
    port INTEGER NOT NULL DEFAULT 0 CHECK(port BETWEEN 0 AND 65535),
    interval_seconds INTEGER NOT NULL DEFAULT 5 CHECK(interval_seconds BETWEEN 1 AND 86400),
    timeout_seconds INTEGER NOT NULL DEFAULT 2 CHECK(timeout_seconds BETWEEN 1 AND 300),
    failure_threshold INTEGER NOT NULL DEFAULT 3 CHECK(failure_threshold BETWEEN 1 AND 100),
    recovery_threshold INTEGER NOT NULL DEFAULT 2 CHECK(recovery_threshold BETWEEN 1 AND 100),
    sound_name TEXT NOT NULL DEFAULT 'default',
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0, 1)), options_json TEXT NOT NULL DEFAULT '{}', archived_at_ms INTEGER,
    CHECK(type <> 'tcp' OR port BETWEEN 1 AND 65535)
);

INSERT INTO monitors_v7(id, name, group_name, type, host, port, interval_seconds, timeout_seconds, failure_threshold, recovery_threshold, sound_name, enabled, options_json, archived_at_ms) SELECT id, name, group_name, type, host, port, interval_seconds, timeout_seconds, failure_threshold, recovery_threshold, sound_name, enabled, options_json, archived_at_ms FROM monitors;

CREATE TABLE users_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('admin','operator')),
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    created_at_ms INTEGER NOT NULL
);

INSERT INTO users_v7(id, username, password_hash, role, enabled, created_at_ms) SELECT id, username, password_hash, role, enabled, created_at_ms FROM users;

CREATE TABLE sessions_v7 (
    token_hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users_v7(id) ON DELETE CASCADE,
    created_at_ms INTEGER NOT NULL,
    last_seen_ms INTEGER NOT NULL,
    expires_at_ms INTEGER NOT NULL
);

INSERT INTO sessions_v7(token_hash, user_id, created_at_ms, last_seen_ms, expires_at_ms) SELECT token_hash, user_id, created_at_ms, last_seen_ms, expires_at_ms FROM sessions;

CREATE TABLE audit_log_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp_ms INTEGER NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    target TEXT NOT NULL,
    outcome TEXT NOT NULL,
    remote_ip TEXT NOT NULL
);

INSERT INTO audit_log_v7(id, timestamp_ms, actor, action, target, outcome, remote_ip) SELECT id, timestamp_ms, actor, action, target, outcome, remote_ip FROM audit_log;

CREATE TABLE incidents_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id INTEGER NOT NULL REFERENCES monitor_identities(id) ON DELETE RESTRICT,
    started_at_ms INTEGER NOT NULL,
    recovered_at_ms INTEGER,
    reason TEXT NOT NULL, closed_at_ms INTEGER, closure_reason TEXT NOT NULL DEFAULT '', monitor_name TEXT NOT NULL DEFAULT '', monitor_group TEXT NOT NULL DEFAULT '', monitor_type TEXT NOT NULL DEFAULT '', monitor_host TEXT NOT NULL DEFAULT '', monitor_port INTEGER NOT NULL DEFAULT 0, acknowledged_at_ms INTEGER, acknowledged_by TEXT NOT NULL DEFAULT '',
    CHECK(recovered_at_ms IS NULL OR recovered_at_ms >= started_at_ms)
);

INSERT INTO incidents_v7(id, monitor_id, started_at_ms, recovered_at_ms, reason, closed_at_ms, closure_reason, monitor_name, monitor_group, monitor_type, monitor_host, monitor_port, acknowledged_at_ms, acknowledged_by) SELECT id, monitor_id, started_at_ms, recovered_at_ms, reason, closed_at_ms, closure_reason, monitor_name, monitor_group, monitor_type, monitor_host, monitor_port, acknowledged_at_ms, acknowledged_by FROM incidents;

CREATE TABLE incident_notes_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    incident_id INTEGER NOT NULL REFERENCES incidents_v7(id) ON DELETE CASCADE,
    created_at_ms INTEGER NOT NULL,
    actor TEXT NOT NULL,
    note TEXT NOT NULL CHECK(length(trim(note)) BETWEEN 1 AND 2000)
);

INSERT INTO incident_notes_v7(id, incident_id, created_at_ms, actor, note) SELECT id, incident_id, created_at_ms, actor, note FROM incident_notes;

CREATE TABLE transient_failures_v7 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id INTEGER NOT NULL REFERENCES monitor_identities(id) ON DELETE RESTRICT,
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

INSERT INTO transient_failures_v7(id, monitor_id, started_at_ms, recovered_at_ms, failures, reason, monitor_name, monitor_group, monitor_type, monitor_host, monitor_port) SELECT id, monitor_id, started_at_ms, recovered_at_ms, failures, reason, monitor_name, monitor_group, monitor_type, monitor_host, monitor_port FROM transient_failures;

DROP TABLE incident_notes;

DROP TABLE transient_failures;

DROP TABLE incidents;

DROP TABLE sessions;

DROP TABLE users;

DROP TABLE audit_log;

DROP TABLE monitors;

DROP TABLE monitor_groups;

ALTER TABLE monitor_groups_v7 RENAME TO monitor_groups;

ALTER TABLE monitors_v7 RENAME TO monitors;

ALTER TABLE users_v7 RENAME TO users;

ALTER TABLE sessions_v7 RENAME TO sessions;

ALTER TABLE audit_log_v7 RENAME TO audit_log;

ALTER TABLE incidents_v7 RENAME TO incidents;

ALTER TABLE incident_notes_v7 RENAME TO incident_notes;

ALTER TABLE transient_failures_v7 RENAME TO transient_failures;

CREATE INDEX incidents_by_monitor
    ON incidents(monitor_id, started_at_ms DESC);

CREATE UNIQUE INDEX one_open_incident_per_monitor ON incidents(monitor_id)
    WHERE recovered_at_ms IS NULL AND closed_at_ms IS NULL;

CREATE INDEX sessions_user ON sessions(user_id);

CREATE INDEX sessions_expiry ON sessions(expires_at_ms);

CREATE INDEX incident_notes_incident ON incident_notes(incident_id,id);

CREATE INDEX transient_recovery ON transient_failures(recovered_at_ms,monitor_id);

CREATE INDEX incidents_recovery ON incidents(recovered_at_ms,monitor_id);

CREATE INDEX incidents_started ON incidents(started_at_ms DESC);

CREATE INDEX monitors_sound ON monitors(sound_name);

CREATE TRIGGER monitors_group_insert BEFORE INSERT ON monitors
WHEN NOT EXISTS (SELECT 1 FROM monitor_groups WHERE name=NEW.group_name)
BEGIN SELECT RAISE(ABORT,'unknown monitor group'); END;

CREATE TRIGGER monitors_group_update BEFORE UPDATE OF group_name ON monitors
WHEN NOT EXISTS (SELECT 1 FROM monitor_groups WHERE name=NEW.group_name)
BEGIN SELECT RAISE(ABORT,'unknown monitor group'); END;

CREATE TRIGGER groups_protect_delete BEFORE DELETE ON monitor_groups
WHEN OLD.name='Default' OR EXISTS(SELECT 1 FROM monitors WHERE group_name=OLD.name)
BEGIN SELECT RAISE(ABORT,'group is reserved or assigned'); END;

CREATE TRIGGER groups_protect_rename BEFORE UPDATE OF name ON monitor_groups
WHEN OLD.name='Default'
BEGIN SELECT RAISE(ABORT,'Default group is reserved'); END;

CREATE TRIGGER groups_cascade_rename AFTER UPDATE OF name ON monitor_groups
BEGIN UPDATE monitors SET group_name=NEW.name WHERE group_name=OLD.name; END;

CREATE TRIGGER monitors_sound_insert BEFORE INSERT ON monitors
    WHEN NOT EXISTS(SELECT 1 FROM sounds WHERE sound_key=NEW.sound_name)
    BEGIN SELECT RAISE(ABORT,'unknown sound'); END;

CREATE TRIGGER monitors_sound_update BEFORE UPDATE OF sound_name ON monitors
    WHEN NOT EXISTS(SELECT 1 FROM sounds WHERE sound_key=NEW.sound_name)
    BEGIN SELECT RAISE(ABORT,'unknown sound'); END;

CREATE TRIGGER sounds_protect_delete BEFORE DELETE ON sounds
    WHEN OLD.builtin=1 OR EXISTS(SELECT 1 FROM monitors WHERE sound_name=OLD.sound_key)
    BEGIN SELECT RAISE(ABORT,'sound in use or protected'); END;

CREATE VIEW connectivity_events AS
    SELECT id, 'incident' AS kind, monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, closed_at_ms, closure_reason, reason, acknowledged_at_ms,
        acknowledged_by, 0 AS failures FROM incidents
    UNION ALL
    SELECT id, 'transient', monitor_id, monitor_name, monitor_group,
        monitor_type, monitor_host, monitor_port, started_at_ms,
        recovered_at_ms, NULL, '', reason, NULL, '', failures FROM transient_failures;

-- Register every creation, including manual SQL inserts. Explicit reuse is rejected.
CREATE TRIGGER monitors_reject_reused_identity BEFORE INSERT ON monitors
WHEN NEW.id>0 AND EXISTS(SELECT 1 FROM monitor_identities WHERE id=NEW.id)
BEGIN SELECT RAISE(ABORT,'monitor id was already used'); END;
CREATE TRIGGER monitors_register_identity AFTER INSERT ON monitors
BEGIN INSERT INTO monitor_identities(id) VALUES(NEW.id); END;
CREATE TRIGGER monitors_immutable_id BEFORE UPDATE OF id ON monitors
WHEN NEW.id <> OLD.id BEGIN SELECT RAISE(ABORT,'monitor id is immutable'); END;
CREATE TRIGGER monitors_protect_open_incident BEFORE DELETE ON monitors
WHEN EXISTS(SELECT 1 FROM incidents WHERE monitor_id=OLD.id AND recovered_at_ms IS NULL AND closed_at_ms IS NULL)
BEGIN SELECT RAISE(ABORT,'close active incident before deleting monitor'); END;
CREATE TRIGGER incidents_require_live_monitor BEFORE INSERT ON incidents
WHEN NOT EXISTS(SELECT 1 FROM monitors WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'monitor not configured'); END;
CREATE TRIGGER transients_require_live_monitor BEFORE INSERT ON transient_failures
WHEN NOT EXISTS(SELECT 1 FROM monitors WHERE id=NEW.monitor_id)
BEGIN SELECT RAISE(ABORT,'monitor not configured'); END;
CREATE INDEX incident_completion ON incidents(COALESCE(recovered_at_ms,closed_at_ms));
CREATE INDEX audit_log_time ON audit_log(timestamp_ms);

