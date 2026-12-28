-- v8: keep legacy group_name as primary association for older API clients.
ALTER TABLE monitor_groups ADD COLUMN parent_id INTEGER REFERENCES monitor_groups(id) ON DELETE RESTRICT;
CREATE INDEX monitor_groups_parent ON monitor_groups(parent_id);
CREATE TABLE monitor_group_members (
    monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    group_id INTEGER NOT NULL REFERENCES monitor_groups(id) ON DELETE RESTRICT,
    PRIMARY KEY(monitor_id,group_id)
);
CREATE INDEX monitor_group_members_group ON monitor_group_members(group_id,monitor_id);
INSERT INTO monitor_group_members SELECT m.id,g.id FROM monitors m JOIN monitor_groups g ON g.name=m.group_name;
CREATE TRIGGER group_parent_insert BEFORE INSERT ON monitor_groups
WHEN NEW.parent_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM monitor_groups WHERE id=NEW.parent_id AND parent_id IS NULL AND name<>'Default')
BEGIN SELECT RAISE(ABORT,'parent must be a root group'); END;
CREATE TRIGGER group_parent_immutable BEFORE UPDATE OF parent_id ON monitor_groups
WHEN NEW.parent_id IS NOT OLD.parent_id
BEGIN SELECT RAISE(ABORT,'group parent is immutable'); END;
CREATE TRIGGER group_members_protect_delete BEFORE DELETE ON monitor_groups
WHEN EXISTS(SELECT 1 FROM monitor_group_members WHERE group_id=OLD.id) OR EXISTS(SELECT 1 FROM monitor_groups WHERE parent_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'group in use or has children'); END;
CREATE TRIGGER monitor_members_insert AFTER INSERT ON monitors
BEGIN INSERT OR IGNORE INTO monitor_group_members SELECT NEW.id,id FROM monitor_groups WHERE name=NEW.group_name; END;
CREATE TRIGGER monitor_members_legacy_update AFTER UPDATE OF group_name ON monitors
WHEN NEW.group_name<>OLD.group_name
BEGIN
    DELETE FROM monitor_group_members WHERE monitor_id=NEW.id AND group_id IN (SELECT id FROM monitor_groups WHERE name=OLD.group_name);
    INSERT OR IGNORE INTO monitor_group_members SELECT NEW.id,id FROM monitor_groups WHERE name=NEW.group_name;
END;
