CREATE TABLE monitor_groups (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE CHECK(length(trim(name)) > 0)
);
INSERT INTO monitor_groups(name) VALUES('Default');
UPDATE monitors SET group_name='Default' WHERE length(trim(group_name))=0;
INSERT OR IGNORE INTO monitor_groups(name) SELECT DISTINCT group_name FROM monitors;
ALTER TABLE monitors ADD COLUMN archived_at_ms INTEGER;
ALTER TABLE incidents ADD COLUMN closed_at_ms INTEGER;
ALTER TABLE incidents ADD COLUMN closure_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN monitor_name TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN monitor_group TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN monitor_type TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN monitor_host TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN monitor_port INTEGER NOT NULL DEFAULT 0;
UPDATE incidents SET
    monitor_name = (SELECT name FROM monitors WHERE id=incidents.monitor_id),
    monitor_group = (SELECT group_name FROM monitors WHERE id=incidents.monitor_id),
    monitor_type = (SELECT type FROM monitors WHERE id=incidents.monitor_id),
    monitor_host = (SELECT host FROM monitors WHERE id=incidents.monitor_id),
    monitor_port = (SELECT port FROM monitors WHERE id=incidents.monitor_id);
UPDATE incidents SET closed_at_ms=MAX(started_at_ms,CAST(strftime('%s','now') AS INTEGER)*1000),
    closure_reason='monitor_disabled_before_upgrade'
WHERE recovered_at_ms IS NULL AND closed_at_ms IS NULL
    AND monitor_id IN (SELECT id FROM monitors WHERE enabled=0);
DROP INDEX one_open_incident_per_monitor;
CREATE UNIQUE INDEX one_open_incident_per_monitor ON incidents(monitor_id)
    WHERE recovered_at_ms IS NULL AND closed_at_ms IS NULL;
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
