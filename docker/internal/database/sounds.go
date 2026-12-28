package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const MaxSoundBytes = 2 * 1024 * 1024
const MaxCustomSounds = 100

type Sound struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Filename string `json:"filename"`
	MIME     string `json:"mime"`
	Size     int64  `json:"size"`
	Builtin  bool   `json:"builtin"`
	Fallback bool   `json:"fallback"`
	UsedBy   int    `json:"used_by"`
	Updated  int64  `json:"updated_at_ms"`
}

func (s *Store) ListSounds(ctx context.Context) ([]Sound, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id,s.sound_key,s.name,s.filename,s.mime,COALESCE(length(s.data),0),s.builtin,
        (s.data IS NULL AND s.builtin=0),COUNT(m.id),s.updated_at_ms
        FROM sounds s LEFT JOIN monitors m ON m.sound_name=s.sound_key
        GROUP BY s.id ORDER BY s.builtin DESC,s.name COLLATE NOCASE,s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Sound{}
	for rows.Next() {
		var v Sound
		if err = rows.Scan(&v.ID, &v.Key, &v.Name, &v.Filename, &v.MIME, &v.Size, &v.Builtin, &v.Fallback, &v.UsedBy, &v.Updated); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

type SoundFile struct {
	Key, MIME string
	Data      []byte
	Updated   int64
}

func (s *Store) SoundAudio(ctx context.Context, id int64) (SoundFile, error) {
	var f SoundFile
	err := s.db.QueryRowContext(ctx, "SELECT sound_key,mime,data,updated_at_ms FROM sounds WHERE id=?", id).Scan(&f.Key, &f.MIME, &f.Data, &f.Updated)
	if errors.Is(err, sql.ErrNoRows) || f.Key == "none" {
		return f, ErrNotFound
	}
	return f, err
}

func validateSoundName(name string) error {
	if !ValidName(name, 80) {
		return fmt.Errorf("%w: sound name must contain 1–80 characters", ErrInvalid)
	}
	return nil
}
func validateSoundFile(filename, mime string, data []byte) error {
	if !ValidName(filename, 200) || filepath.Base(filename) != filename || strings.ContainsAny(filename, "/\\") {
		return fmt.Errorf("%w: invalid filename", ErrInvalid)
	}
	if len(data) == 0 || len(data) > MaxSoundBytes {
		return fmt.Errorf("%w: audio file must be 1 byte–2 MiB", ErrInvalid)
	}
	if mime != "audio/wav" && mime != "audio/mpeg" {
		return fmt.Errorf("%w: only WAV and MP3 are supported", ErrInvalid)
	}
	return nil
}
func uniqueSoundName(ctx context.Context, tx *sql.Tx, name string, id int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sounds WHERE name=? COLLATE NOCASE AND id<>?", name, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: a sound with this name already exists", ErrConflict)
	}
	return nil
}
func (s *Store) CreateSound(ctx context.Context, name, filename, mime string, data []byte) (int64, error) {
	if err := validateSoundName(name); err != nil {
		return 0, err
	}
	if err := validateSoundFile(filename, mime, data); err != nil {
		return 0, err
	}
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return 0, err
	}
	key := "sound-" + hex.EncodeToString(raw[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = uniqueSoundName(ctx, tx, name, 0); err != nil {
		return 0, err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sounds WHERE builtin=0 AND data IS NOT NULL").Scan(&count); err != nil {
		return 0, err
	}
	if count >= MaxCustomSounds {
		return 0, fmt.Errorf("%w: maximum 100 uploaded sounds", ErrConflict)
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO sounds(sound_key,name,filename,mime,data,updated_at_ms) VALUES(?,?,?,?,?,?)", key, name, filename, mime, data, time.Now().UnixMilli())
	if err != nil {
		return 0, sqliteError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func (s *Store) UpdateSound(ctx context.Context, id int64, name, filename, mime string, data []byte) error {
	if err := validateSoundName(name); err != nil {
		return err
	}
	if data != nil {
		if err := validateSoundFile(filename, mime, data); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var builtin, uploaded bool
	err = tx.QueryRowContext(ctx, "SELECT builtin,data IS NOT NULL FROM sounds WHERE id=?", id).Scan(&builtin, &uploaded)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if builtin {
		return fmt.Errorf("%w: built-in sound cannot be changed", ErrConflict)
	}
	if err = uniqueSoundName(ctx, tx, name, id); err != nil {
		return err
	}
	if data != nil {
		if !uploaded {
			var count int
			if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sounds WHERE builtin=0 AND data IS NOT NULL").Scan(&count); err != nil {
				return err
			}
			if count >= MaxCustomSounds {
				return fmt.Errorf("%w: maximum 100 uploaded sounds", ErrConflict)
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE sounds SET name=?,filename=?,mime=?,data=?,updated_at_ms=? WHERE id=?", name, filename, mime, data, time.Now().UnixMilli(), id)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE sounds SET name=?,updated_at_ms=? WHERE id=?", name, time.Now().UnixMilli(), id)
	}
	if err != nil {
		return sqliteError(err)
	}
	return tx.Commit()
}
func (s *Store) DeleteSound(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var key string
	var builtin bool
	err = tx.QueryRowContext(ctx, "SELECT sound_key,builtin FROM sounds WHERE id=?", id).Scan(&key, &builtin)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if builtin {
		return fmt.Errorf("%w: built-in sound cannot be deleted", ErrConflict)
	}
	var used int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM monitors WHERE sound_name=?", key).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: sound is assigned to %d monitor(s), including archived monitors", ErrConflict, used)
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sounds WHERE id=?", id); err != nil {
		return sqliteError(err)
	}
	return tx.Commit()
}

type SoundAlert struct {
	IncidentID   int64  `json:"incident_id"`
	MonitorID    int64  `json:"monitor_id"`
	Name         string `json:"name"`
	SoundID      int64  `json:"sound_id"`
	SoundName    string `json:"sound_name"`
	SoundUpdated int64  `json:"sound_updated_at_ms"`
}

// Current server-authoritative eligible alerts, not a history of all failed probes.
func (s *Store) ActiveSoundAlerts(ctx context.Context) ([]SoundAlert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id,m.id,m.name,s.id,s.name,s.updated_at_ms
        FROM incidents i JOIN monitors m ON m.id=i.monitor_id JOIN sounds s ON s.sound_key=m.sound_name
        WHERE i.recovered_at_ms IS NULL AND i.closed_at_ms IS NULL AND i.acknowledged_at_ms IS NULL
        AND m.enabled=1 AND m.archived_at_ms IS NULL AND s.sound_key<>'none'
        ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SoundAlert{}
	for rows.Next() {
		var a SoundAlert
		if err = rows.Scan(&a.IncidentID, &a.MonitorID, &a.Name, &a.SoundID, &a.SoundName, &a.SoundUpdated); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
