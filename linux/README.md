# NOC Connectivity Monitor — STEP 07
**v0.11.0 | Go 1.22+ | SQLite schema v8**

## v0.11.0 — Multi-group dan sound default enable

- Satu monitor dapat memilih 1–100 group. Parent group mencakup child langsung; hanya dua tingkat.
- Group dipilih lewat checkbox pada **Configuration → Monitors → Add/Edit**.
- Pada **Configuration → Groups → Add group**, pilih parent (opsional). Group existing dapat di-rename; parent assignment tidak dapat dipindah guna menjaga hierarki. Buat group baru dan pindahkan monitor bila perlu.
- Nama child boleh sama di parent berbeda; path lengkap tampil pada dashboard dan histori. Path maksimal 100 karakter, pemisah ` / ` dicadangkan.
- Parent/child count dan dashboard menghitung setiap monitor satu kali. Group yang masih dipakai (termasuk monitor archive) atau memiliki child tidak dapat dihapus.
- SQLite v7 → v8: membership lama dimigrasikan otomatis, ID, sound, account, config, dan riwayat native tetap utuh. Histori sebelum upgrade menampilkan group tunggal lama; kejadian baru mencatat seluruh membership saat event dibuat.
- Sound alert default ON, khusus DOWN dan belum di-ACK. Pilihan Disable/Enable disimpan pada browser; Mute tetap sementara. Jika browser menolak autoplay, klik dashboard saat ada alert yang menunggu untuk memberi izin; kontrol Test tersedia. Jika kebijakan browser tetap memblokir, izinkan audio pada pengaturan situs. Jangan mengandalkan sound sebagai satu-satunya mekanisme alert.
- Browser mendukung Web Locks: satu tab aktif untuk alert; jika tab tersebut ditutup, tab lain dapat memperoleh lock pada pemeriksaan berikutnya.
- Sebelum upgrade: stop service/container, backup lengkap konfigurasi dan database (termasuk sidecar jika ada), verifikasi backup. Schema v8 tidak kompatibel dengan binary v0.10.3; rollback memerlukan binary lama **dan** backup database pra-upgrade. Jangan downgrade database in-place.

## v0.10.3 session policy

Admin: 30 minutes without authenticated requests, maximum 8 hours after
login. Automatic dashboard polling counts as activity. Operator: no idle
or absolute limit for new logins. A browser-session cookie has no fixed
expiration but the browser can clear it on exit. Log out and log in once
after upgrade. Logout, password or role change, account disable/delete
revoke sessions. Existing data, config and SQLite schema remain unchanged.

## v0.10.2 maintenance update (Step 09 remains pending)

- Permanent Delete for Admin users on Monitoring Configuration and Users.
  Archive/Restore remains available; deleting a monitor removes its configuration,
  not the retained historical events or their immutable monitor ID. A current
  open incident is closed administratively with reason monitor_deleted.
- A user cannot delete their own account or the last enabled administrator;
  deleted users' sessions are revoked. Audit events retain their existing actor
  text. Groups may already be deleted by Admin when empty; Default is protected.
- Independent retention for completed incidents/transients (notes follow their
  incident) and Audit Log. **Both default to 30 days**. Active incidents remain
  regardless of age. Flapping continues to use its 10-minute rolling window.
- Fixed column widths for Incident History, Active Incidents, Transient
  Failures and Flapping. Header sorting and sticky header remain.
- The SQLite migration to schema v8 preserves data before retention is applied.
  No live database or TLS files are included.

### Retention configuration

In the existing live config.json, optionally add this object at the top level
(with a comma separating it from the previous field). If omitted, all defaults
below are applied automatically. Changes take effect at next normal startup.

```json
"retention": {
  "history_days": 30,
  "audit_days": 30,
  "cleanup_interval_hours": 24
}
```

To keep audit events for 180 days, set only audit_days to 180 **before the first
normal start of v0.10.2**. History and audit limits accept 1–3650 days; cleanup
interval 1–24 hours. Read queries hide completed events and audit rows beyond
the configured time limit even between cleanup runs. Physical deletion runs
at normal startup and every configured interval. Startup cleanup is not run
with -init-db or administrative bootstrap/reset flags. Rows deleted by
retention are not recoverable by increasing the number later. SQLite reuses
free pages; the DB file may not immediately shrink.

### Upgrade from existing v0.10.1

Build separately; do not stop or replace the live application until successful:

```bash
cd ~/projects
test ! -e ncm_step07_maintenance && unzip NCM_STEP07_v0.10.2.zip
cd ncm_step07_maintenance
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -buildvcs=false -o bin/ncm ./cmd/ncm
```

After successful build, gracefully stop the old NCM process/service. Back up
the database, config and old executable while no other NCM instance is running.

```bash
cd ~/projects/ncm_step07
umask 077
stamp=$(date +%Y%m%d-%H%M%S)
mkdir -p backups
cp -p bin/ncm "backups/ncm-v0.10.1-${stamp}"
cp -p config.json "backups/config-${stamp}.json"
sqlite3 data/ncm.db ".backup 'backups/ncm-schema6-${stamp}.db'"
sqlite3 "backups/ncm-schema6-${stamp}.db" "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
```

Confirm schema 6, integrity ok and no foreign key violation rows. Stop if any
command fails. Keep this backup outside runtime cleanup. Keep the existing
config.json, data directory and TLS files; add retention settings if desired.
Install the new binary and migrate without running retention first:

```bash
install -m 0755 ../ncm_step07_maintenance/bin/ncm bin/ncm.new &&
mv bin/ncm.new bin/ncm
./bin/ncm -config config.json -init-db
sqlite3 data/ncm.db "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
```

Expected after v0.11.0: schema 8, ok, no foreign-key violations. Verify any required older
audit records are backed up. Start normal operation only then:

```bash
./bin/ncm -config config.json
```

Normal startup applies the configured retention and logs deleted counts.
Hard refresh the browser. Roll back only with the **matching saved schema
6 database, config and binary**, after stopping v0.10.2. Restoring that
backup replaces any writes made after it; keep a separate v7 DB backup first.
Do not start older NCM binaries with a schema 8 database.

See docs/STEP07_V0102.md for tests and behavior.

---

## Historical UI maintenance release (v0.10.1; reference only)

- Dashboard and Monitor Management cards count records that match all selected
  filters, before pagination. The dashboard's sidebar DOWN count remains global.
- Sort by clicking a data column header. First click ascends, second descends;
  the arrow shows the direction. Existing Dashboard sort presets remain available.
- Incident and transient sorting is executed by SQLite before pagination and CSV
  export. Audit uses sorted server-side pages with a fixed snapshot ID ceiling.
- All table headers have a navy background, contrasting labels and sticky
  positioning inside a scrollable table. Action columns and the constant
  Flapping status column are not sortable.
- Existing sound alerts, users, events, migrations and configuration are retained.
  Database schema remains v6.

### Historical upgrade from v0.10.0 to v0.10.1 (reference only)

Upload the new ZIP to ~/projects; build in a separate directory first.

```bash
cd ~/projects
test ! -e ncm_step07_ui && unzip NCM_STEP07_v0.10.1.zip
cd ncm_step07_ui
go version
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -buildvcs=false -o bin/ncm ./cmd/ncm
```

Stop if any command fails. Stop the existing NCM process gracefully, then
replace only its binary. These commands assume the existing deployment
is ~/projects/ncm_step07. Do not overwrite its config, data or TLS directory.

```bash
cd ~/projects/ncm_step07
cp -p bin/ncm "bin/ncm.v0.10.0.$(date +%Y%m%d-%H%M%S).bak"
sqlite3 data/ncm.db ".backup 'data/ncm-before-v0101.db'"
install -m 0755 ../ncm_step07_ui/bin/ncm bin/ncm.new
mv bin/ncm.new bin/ncm
./bin/ncm -config config.json
```

If managed by a service, use its normal stop/start commands instead. Verify
the log reports v0.10.1, hard-refresh the browser, and test filters and sorting.
No schema migration or config.json changes are necessary. If needed, stop the
application and restore the saved v0.10.0 executable. See
docs/STEP07_UI_REVISION.md for acceptance checks.

## Original Step 07 sound features (v0.10.0)

This release builds on Step 06 v0.9.1. Existing monitors, dashboard, incident
history, acknowledgment, notes, transient history, flapping, authentication,
audit and HTTPS stay available. Sound alerts are only for confirmed DOWN
incidents. There is no recovery, transient or additional flapping alert.

## Features
- Configuration > Sounds (Admin): Add Sound, edit name or replace audio,
  preview, and delete unassigned custom sounds.
- Add/Edit Monitor: select a sound for DOWN alerts, preview, or select No sound.
- Sound library: built-in Default (original short WAV pulse) and No sound.
  Previous non-default sound names are retained as legacy catalog entries,
  initially using the Default sound until a file is uploaded. Built-ins
  cannot be deleted/edited. A custom sound assigned to any monitor (including
  an archived monitor) cannot be deleted. Reassign the monitor first.
- Custom PCM WAV (mono/stereo, 8–48 kHz, 8/16/24/32-bit) or MP3
  (MPEG layer III), maximum 2 MiB per file, maximum 100 uploaded audio files.
  Validates file structure/limits server-side; the browser performs actual
  decoding. Audio BLOBs and metadata are in SQLite, so the database backup
  includes all custom sounds. No external files or CDN required.
- Dashboard: Enable & test, Disable, Mute/Unmute, volume, and test any sound.
  Initial volume 50%, saved per browser. Enable explicitly plays a short
  built-in test tone to satisfy browser autoplay policies; test sounds are
  manual actions, not incident alerts.
- Each dashboard checks current eligible server incidents every 5 seconds.
  Only enabled, non-archived, open, unacknowledged incidents with a sound
  assigned are eligible. Already-open unacknowledged incidents are eligible
  immediately after enabling. Once acknowledged, recovered or administratively
  closed, the current/queued sound stops on the next successful sync.
- A single reusable audio element and fair round-robin queue play eligible
  incidents sequentially. Each incident becomes eligible again 30s after
  its last playback attempt. Actual repeat timing may be longer when many
  incidents are queued. Each clip is capped at 15 seconds per playback,
  including previews. No playback from stale alert data.
- Web Locks (where supported by the browser/secure context) prevents a
  second dashboard tab on the same origin from running an overlapping queue.
  On browsers without Web Locks, keep only one alert-enabled dashboard tab
  per browser profile.
- Operators can play/preview catalog sounds and use alert controls, but
  configuration/sound upload/edit/delete routes are Admin-only. Mutations
  are recorded in the existing audit log, without audio bytes.

## Historical upgrade from Step 06 v0.9.1 to Step 07 v0.10.0 (reference only)
The current live directory is assumed to be ~/projects/ncm_step06,
including config.json, data/ncm.db and tls/ncm.crt + tls/ncm.key.
Adjust the commands if your actual live paths differ.

### 1. Extract/build (do not stop old application yet)
Upload the ZIP to ~/projects. In a new directory:

```bash
cd ~/projects
test ! -e ncm_step07 && unzip NCM_STEP07_v0.10.0.zip
cd ncm_step07
go version
go mod tidy
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -buildvcs=false -o bin/ncm ./cmd/ncm
```

Stop if any command fails or the target directory already exists.
Go 1.22+, gcc/CGO dependencies, SQLite CLI and prior system dependencies
are required. Do not start this binary using a blank database.

### 2. Stop existing Step 06 and copy the previous deployment
Stop NCM gracefully (Ctrl+C in the original foreground terminal, or stop
the actual service). Check the old config.json and ensure the old scheduler
is stopped before proceeding. In the new directory only:

```bash
cd ~/projects/ncm_step07
umask 077
cp ~/projects/ncm_step06/config.json config.json
test ! -e tls && cp -a ~/projects/ncm_step06/tls ./tls
mkdir -p data
chmod 700 data tls
chmod 600 tls/ncm.key
test -f ~/projects/ncm_step06/data/ncm.db && test ! -e data/ncm.db && \
 sqlite3 ~/projects/ncm_step06/data/ncm.db ".backup 'data/ncm.db'"
chmod 600 data/ncm.db
```

If a guard/backup fails, stop. Do not initialize/migrate an empty DB.
For custom/absolute database_path or TLS paths, adjust the new config to
a separate DB copy; do not migrate the old database directly. Compare
record counts and verify both DBs are v5 before continuing:

```bash
sqlite3 ~/projects/ncm_step06/data/ncm.db 'PRAGMA user_version; SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
sqlite3 data/ncm.db 'PRAGMA user_version; SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
```

### 3. Migrate and validate the copy
```bash
./bin/ncm -config config.json -init-db
sqlite3 data/ncm.db 'PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;'
sqlite3 data/ncm.db '.tables'
sqlite3 data/ncm.db 'SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
sqlite3 data/ncm.db 'SELECT id,sound_key,name,builtin FROM sounds;'
```

Expect schema version **6**, integrity_check **ok**, no foreign_key_check
rows, previous table counts unchanged, plus sounds table and built-in
default/none. No user account recreation is required.
The v5 database in Step 06 remains intact for rollback.

### 4. Start Step 07
```bash
./bin/ncm -config config.json
```
Open existing HTTPS address (handover https://192.0.2.10:8080).
Use the previous credentials. Never run both schedulers against the same DB
or both listeners on the same port. Refresh the browser with Ctrl+F5.

## Acceptance tests (Lab monitors only)
1. Admin: Configuration > Sounds. Built-in Default and No sound are present.
   Add a short PCM WAV or MP3, preview, rename, then replace its file.
2. Assign the custom sound to an existing lab monitor in Add/Edit Monitor.
   Attempt to delete the assigned sound: it must be rejected. No Sound
   should be available in the same dropdown.
3. Dashboard: click Enable & test, hear the short default test tone. Select
   a custom file in Test sound and verify playback.
4. Cause the lab monitor to fail below Failure Threshold and recover. It
   must go to Transient Failures without audio.
5. Cause a confirmed incident. It should play the assigned DOWN sound.
   Let it persist: repeats after at least 30s per incident (longer if queued).
6. Create another DOWN incident on a lab monitor with a different sound.
   Confirm audio plays sequentially, not simultaneously.
7. From a separate signed-in browser, acknowledge one active incident.
   Its alarm stops on the next successful alert synchronization. A monitor
   that recovers without acknowledgment similarly stops, without recovery sound.
8. Set a monitor to No sound. Confirm its incident still appears normally
   but plays no alert.
9. Mute and unmute, change volume, then refresh: volume persists; explicitly
   enable audio again after reloading. Verify permission restrictions as
   Operator and audit entries for Admin sound changes.
10. Restart NCM, confirm uploaded sound files and monitor assignments persist.

## Operational limits
- Backend connectivity monitoring continues without a browser. Sound playback
  requires an open, signed-in dashboard with sound explicitly enabled.
  Browser autoplay, background tab throttling, operating system mute, sleep,
  network interruption and session expiration can affect timing/playback.
  For reliable Desktop NOC use, keep a dedicated dashboard tab open with
  audio enabled and browser/system sound allowed. Do not depend solely on
  browser audio for critical production incident notification.
- Sound control is dashboard-local. Use another tab for management/history,
  keeping the dashboard tab open. When Web Locks are unavailable, do not
  enable alerts in multiple tabs of the same browser profile.
- The sound library is database-backed; monitor disk space and include
  the SQLite database in backups. Deletion does not guarantee that the
  SQLite file immediately shrinks.
- Source validation in the development environment: JavaScript mock tests
  and standalone SQLite migration tests. Run the included Go tests and
  browser acceptance tests on the server before production deployment.

## Rollback
Stop Step 07, preserve its v6 DB separately. Run the old Step 06 binary
only with its original v5 DB. Do not point v0.9.1 at schema v6.
Post-upgrade changes (including sounds/incidents) do not automatically
synchronize to the older database.

## Developer checks
```bash
CGO_ENABLED=1 go test ./...
node --test tests/*.test.js
python3 tests/migration_v5_test.py
python3 tests/migration_v6_test.py
```
The Node.js and Python checks are development-only. No Node.js, Python,
external audio service, or CDN is required by the running Go application.
