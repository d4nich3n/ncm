CREATE TABLE IF NOT EXISTS monitors (
    id INTEGER PRIMARY KEY,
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
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0, 1)),
    CHECK(type <> 'tcp' OR port BETWEEN 1 AND 65535)
);

CREATE TABLE IF NOT EXISTS incidents (
    id INTEGER PRIMARY KEY,
    monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE RESTRICT,
    started_at_ms INTEGER NOT NULL,
    recovered_at_ms INTEGER,
    reason TEXT NOT NULL,
    CHECK(recovered_at_ms IS NULL OR recovered_at_ms >= started_at_ms)
);

CREATE UNIQUE INDEX IF NOT EXISTS one_open_incident_per_monitor
    ON incidents(monitor_id) WHERE recovered_at_ms IS NULL;
CREATE INDEX IF NOT EXISTS incidents_by_monitor
    ON incidents(monitor_id, started_at_ms DESC);
