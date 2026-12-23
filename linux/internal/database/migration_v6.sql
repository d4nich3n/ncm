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
INSERT INTO sounds(sound_key,name,filename,mime,builtin) VALUES
    ('default','Default','default.wav','audio/wav',1),
    ('none','No sound','','',1);
UPDATE monitors SET sound_name='default' WHERE trim(sound_name)='';
-- Preserve pre-v6 configured names. Until a custom file is assigned they
-- play the bundled default sound, and remain editable in Sound Management.
INSERT INTO sounds(sound_key,name,filename,mime)
    SELECT DISTINCT sound_name,'Legacy: '||sound_name,'default.wav','audio/wav'
    FROM monitors WHERE sound_name NOT IN ('default','none');
CREATE TRIGGER monitors_sound_insert BEFORE INSERT ON monitors
    WHEN NOT EXISTS(SELECT 1 FROM sounds WHERE sound_key=NEW.sound_name)
    BEGIN SELECT RAISE(ABORT,'unknown sound'); END;
CREATE TRIGGER monitors_sound_update BEFORE UPDATE OF sound_name ON monitors
    WHEN NOT EXISTS(SELECT 1 FROM sounds WHERE sound_key=NEW.sound_name)
    BEGIN SELECT RAISE(ABORT,'unknown sound'); END;
CREATE TRIGGER sounds_protect_delete BEFORE DELETE ON sounds
    WHEN OLD.builtin=1 OR EXISTS(SELECT 1 FROM monitors WHERE sound_name=OLD.sound_key)
    BEGIN SELECT RAISE(ABORT,'sound in use or protected'); END;
CREATE TRIGGER sounds_protect_key BEFORE UPDATE OF sound_key ON sounds
    BEGIN SELECT RAISE(ABORT,'sound key is immutable'); END;
CREATE INDEX monitors_sound ON monitors(sound_name);
