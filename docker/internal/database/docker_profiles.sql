-- Persistent profile schema. No history, logs or sessions here.
CREATE TABLE sounds (
    id INTEGER PRIMARY KEY,
    sound_key TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    filename TEXT NOT NULL DEFAULT '',
    mime TEXT NOT NULL DEFAULT '',
    data BLOB,
    builtin INTEGER NOT NULL DEFAULT 0 CHECK(builtin IN (0,1)),
    updated_at_ms INTEGER NOT NULL DEFAULT 0,
    CHECK(data IS NULL OR length(data) BETWEEN 1 AND 2097152)
);
CREATE TABLE monitor_identities (id INTEGER PRIMARY KEY);
CREATE TABLE "monitor_groups" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE CHECK(length(trim(name)) > 0)
);
CREATE TABLE "monitors" (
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
CREATE TABLE "users" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('admin','operator')),
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    created_at_ms INTEGER NOT NULL
);
INSERT INTO monitor_groups(name) VALUES('Default');
INSERT INTO sounds(sound_key,name,filename,mime,builtin) VALUES ('default','Default','default.wav','audio/wav',1),('none','No sound','','',1);
CREATE TRIGGER sounds_protect_key BEFORE UPDATE OF sound_key ON sounds
    BEGIN SELECT RAISE(ABORT,'sound key is immutable'); END;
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
CREATE TRIGGER monitors_reject_reused_identity BEFORE INSERT ON monitors
WHEN NEW.id>0 AND EXISTS(SELECT 1 FROM monitor_identities WHERE id=NEW.id)
BEGIN SELECT RAISE(ABORT,'monitor id was already used'); END;
CREATE TRIGGER monitors_register_identity AFTER INSERT ON monitors
BEGIN INSERT INTO monitor_identities(id) VALUES(NEW.id); END;
CREATE TRIGGER monitors_immutable_id BEFORE UPDATE OF id ON monitors
WHEN NEW.id <> OLD.id BEGIN SELECT RAISE(ABORT,'monitor id is immutable'); END;
PRAGMA application_id=1313033540;
PRAGMA user_version=7;
