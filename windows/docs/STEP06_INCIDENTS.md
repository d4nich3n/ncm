# NOC Connectivity Monitor — STEP 06 (after STEP 08)
**v0.9.0 | Go 1.22+ | Ubuntu Server | Schema v5**

## What changed
- Active incidents with acknowledgment (first actor and timestamp; active only).
- Incident history with filters, duration, recovery versus administrative closure.
- Append-only incident handling notes (Admin and Operator); notes can also be added to closed incidents.
- Transient Failure History: one row per completed streak of failed scheduled probes below Failure Threshold, ended by a successful probe while no confirmed incident is open. No incident or sound alert.
- Flapping: current enabled monitors with 3 or more completed transient/recovered incident episodes in a rolling 10-minute window. Administrative closures excluded. Results are based on observed recovery time, current monitor ID and endpoint (host/type/port); not an independent permanent status or alert. When the window expires, the indicator clears automatically; underlying history remains.
- CSV export of selected incident/transient history filters (up to 10,000 rows per export; times UTC).
- Both Admin and Operator can access all incident pages. Existing login, permissions, TLS, dashboard, configuration, and scheduled probes remain. Step 07 audio is NOT included.

## Upgrade from the already running Step 08

The commands assume the handover configuration: Ubuntu host, ~/projects/ncm_step08,
relative database data/ncm.db and relative TLS tls/ncm.crt and tls/ncm.key.
Inspect your actual config first and adapt if paths differ. Do not put passwords
or certificates into the source ZIP; reuse the live TLS files privately.

### 1. Extract and build a new directory (leave Step 08 running until build passes)

Upload the ZIP to ~/projects, then:

```bash
cd ~/projects
test ! -e ncm_step06 && unzip NCM_STEP06_v0.9.0.zip
cd ncm_step06
go version
go mod tidy
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -buildvcs=false -o bin/ncm ./cmd/ncm
```

Stop if ANY command fails. Go 1.22+, gcc, SQLite CLI and previous dependencies must be installed.
Do not overwrite a previously used ncm_step06 directory on retry.

### 2. Preserve the config, cert and DB
First inspect the old config (do not expose it publicly):

```bash
cd ~/projects/ncm_step06
cat ~/projects/ncm_step08/config.json
```

For the default handover paths, stop Step 08 gracefully now (Ctrl+C in the
original foreground terminal, or stop the actual service if configured). Confirm
the old process stopped. Then run these commands once in the new directory:

```bash
umask 077
cp ~/projects/ncm_step08/config.json config.json
cp -a ~/projects/ncm_step08/tls ./tls
mkdir -p data
chmod 700 data tls
chmod 600 tls/ncm.key
test -f ~/projects/ncm_step08/data/ncm.db && test ! -e data/ncm.db && \
  sqlite3 ~/projects/ncm_step08/data/ncm.db ".backup 'data/ncm.db'"
chmod 600 data/ncm.db
```

**If the test/backup failed, stop.** Do not run init-db with an empty path.
If old paths are absolute/custom, manually adjust the new config to a separate
database copy and verify TLS files are readable; never migrate the Step 08 DB directly.
Compare record counts before migrating:

```bash
sqlite3 ~/projects/ncm_step08/data/ncm.db 'PRAGMA user_version; SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
sqlite3 data/ncm.db 'PRAGMA user_version; SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
```

Expected version 4 and matching counts. Keep old config/database as rollback.
Existing passwords and sessions are copied; you do not need to create a new Admin.

### 3. Migrate and verify
```bash
./bin/ncm -config config.json -init-db
sqlite3 data/ncm.db 'PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;'
sqlite3 data/ncm.db '.tables'
sqlite3 data/ncm.db 'SELECT count(*) FROM monitors; SELECT count(*) FROM incidents; SELECT count(*) FROM users; SELECT count(*) FROM audit_log;'
```

Expected schema **5**, integrity_check **ok**, no foreign_key_check rows,
same record counts, new incident_notes and transient_failures tables,
and connectivity_events view. Migration is transactional and additive. 
If anything differs, stop and investigate; do not overwrite the source DB.

### 4. Start
```bash
./bin/ncm -config config.json
```
Open the existing HTTPS address (handover: https://192.0.2.10:8080).
Reuse the trusted certificate from Step 08. Never run two schedulers against
one DB or start both HTTPS processes on the same address/port.

## Acceptance tests
Use lab services/targets only, not production services.
1. Sign in as Admin and Operator. Both can list incidents and add notes; Operator
   must still be blocked from Admin management routes.
2. Test a monitor with 3 failed checks / 2 recovery checks. Make it fail once or
   twice, then succeed. Expect one transient row, no new incident. An unfinished
   streak before restart or a monitor config reset is not classified as a completed event.
3. Fail at least 3 scheduled checks. Expect one Active Incident, start time at
   first failed check. Acknowledge once. Confirm actor/time, add notes and view audit.
4. Restore target. First successful check alone does not recover if threshold=2.
   After second successful check incident goes to history, retaining its acknowledgment
   and notes. No human acknowledgment is required for automatic recovery.
5. Repeat a second incident without acknowledging it. Confirm it recovers and
   history shows Pending acknowledgment (not automatically acknowledged).
6. Complete 3 episodes within 10 minutes on the same enabled endpoint. Confirm
   Flapping appears, then clears when less than 3 episodes remain within window.
7. Disable or change the endpoint during an active incident. Confirm closed,
   not recovered; closure_reason is visible. Archived history is retained.
8. Select filters and export CSV. Validate expected number of rows, UTC fields,
   and durations. Large export requires narrower filters.
9. Check audit events for POST /api/incidents/{id}/ack or /notes. Notes stay in
   incident detail, not the audit payload. No hard-delete or manual recovery routes.
10. Restart Step 06 and verify completed incidents, transient history, ack and
    notes persist. Flapping is recalculated from the preserved completed episodes.

## Behavior and limitations
- Duration = first failed observation through confirmed recovery (or current
  time for open incident, administrative closure time if closed). It estimates
  observed outage, not exact physical downtime. Fixed delays mean check duration
  also affects cadence. Transient duration ends at first observed success.
- Flapping default is fixed at 3 completed episodes/10 minutes. It is independent
  from UP/DOWN. It does not change state or generate extra sounds. It is a rolling
  indicator, no separate flap event storage. Config changes with identical
  host/type/port can still share the same window.
- Complete transient episodes are recorded on recovery, not while pending.
  Unfinished streaks before restart/config reset or failed transient DB writes
  may not be retained; errors are logged. Existing confirmed-incident semantics
  remain unchanged. No per-success probe history.
- Acknowledgment is allowed only while the incident is active; notes may be
  added after recovery. No deletion/edited notes; audit remains best-effort.
- History filters use the monitor metadata snapshot at episode start.
  Dates are local browser time, filter on start time, end exclusive.
  Lists are paginated. Export does not include full notes or flapping view.
- No automatic retention/purge. Monitor disk use. SQLite remains unencrypted;
  keep database/certificate permissions restricted.

## Rollback
Stop v0.9.0 first. Retain its v5 DB separately. Re-run v0.8.0 only with its
original v4 DB and existing configuration. Events since switching will not
automatically sync into the old database; never use v5 directly with v0.8.0.

## Source checks
```bash
CGO_ENABLED=1 go test ./...
node --test tests/*.test.js
python3 tests/migration_v5_test.py
```
Node/Python are optional development checks, not server runtime dependencies.
Historical docs under docs/ reference older packages; use this README for upgrade.
