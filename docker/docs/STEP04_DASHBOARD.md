# NOC Connectivity Monitor (NCM) — STEP 04
**Version:** 0.4.0 | **Linux:** Ubuntu 24.04 | **Go:** 1.22+ | **Architecture:** Agentless

## What changed
- Professional responsive NOC dashboard served by the existing Go HTTP server at /.
- Summary of enabled monitors: Total, UP, DOWN, UNKNOWN.
- Active problems view (filter DOWN; confirmed failure threshold).
- Search target/monitor/group/type/error; group, type and status filters.
- Sort by problems, name, check time or latest check; pagination 25/50/100.
- Monitor details: target, state, interval, timeout, counters, check time, latest error and open incident ID.
- Pending failure/recovery and persistence-error indicators.
- System health view: database, engine, application version and count.
- Status polling defaults to 5 seconds, adjustable from 2 to 30 seconds or paused, plus Refresh button.
- When an API request fails, last successful snapshot is explicitly marked stale. A paused view is also labeled.
- Embedded local HTML/CSS/JS (no CDN, Node.js, or internet required to load dashboard).
- Browser local timezone is displayed; engine timestamps remain UTC in the API.
- Content Security Policy and other basic response headers; no authentication yet.

**Scope:** Step 04 is read-only. No CRUD, sound, acknowledgement, login, or history UI yet. Step 05 will provide monitor/group management; Step 06 adds real-time alert handling. Polling updates the browser view only, it does not start a probe or alter monitoring interval. All probes continue on the Linux server even when the browser closes. Only enabled monitors appear; status counts are for enabled monitor checks, not distinct servers. Check time is complete probe duration, not necessarily network RTT. For a result recorded as 0 ms the UI displays less than 1 ms.

## 1. Prepare
Stop Step 03 with Ctrl+C in its NCM terminal (if running). Keep any Python lab fixtures running for testing; do not delete old source or data.
Unzip the new source from the directory containing the ZIP:
```bash
mkdir -p ~/projects
unzip NCM_STEP04_v0.4.0.zip -d ~/projects
cd ~/projects/ncm_step04
```
No new Linux package or Go dependency is required if Step 03 works. The same SQLite CGO driver is used.

## 2. Build and test
```bash
go mod tidy
go fmt ./...
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -o bin/ncm ./cmd/ncm
```
Optional JavaScript test for development if Node.js is already installed:
```bash
node --check internal/web/assets/dashboard.js
node tests/dashboard.test.js
```
Node.js is NOT needed for using NCM. The JS test uses a mock DOM and API, not a real browser.

## 3. Preserve Step 03 configuration and database
Step 04 uses unchanged schema version 2. If the previous database exists in the default location, copy it using SQLite online backup, with Step 03 stopped. Do not overwrite an existing Step 04 database.
```bash
mkdir -p data
chmod 700 data
test -f ~/projects/ncm_step03/data/ncm.db && test ! -e data/ncm.db && sqlite3 ~/projects/ncm_step03/data/ncm.db ".backup 'data/ncm.db'"
```
If Step 03 used a custom database_path, replace the input path accordingly. If no old database exists, skip the copy; initialize a new DB, optionally import examples/demo.sql and start examples/lab_services.py (see docs/STEP03_CONNECTIVITY_METHODS.md). Review config.json and carry forward custom port/check concurrency where needed. Do not expose unauthenticated HTTP to the network.
```bash
./bin/ncm -config config.json -init-db
chmod 600 data/ncm.db
sqlite3 data/ncm.db 'PRAGMA user_version;'
sqlite3 -header -column data/ncm.db "SELECT id,name,type,enabled FROM monitors;"
```
Expected schema version: 2. The backup copy preserves old monitor IDs, options and incident history. The two DB copies are separate; run only one NCM instance for the intended data set.

## 4. Run NCM
```bash
./bin/ncm -config config.json
```
Defaults: 127.0.0.1:8080, no login. From another terminal on Linux:
```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/api/status
```
Expected health version: 0.4.0.
For a browser on the server itself open http://127.0.0.1:8080/.
For a browser on a remote admin PC, use SSH local port forwarding instead of opening the unauthenticated port on the network. Run from the admin PC (replace IP_SERVER):
```bash
ssh -N -L 18080:127.0.0.1:8080 noc@IP_SERVER
```
Keep that SSH session running and open http://127.0.0.1:18080/ on the admin PC. If using another web port on the Linux server, adjust the destination port in SSH -L.

## 5. Verify dashboard functionality
- Dashboard opens with live status and version.
- If all nine retained Step 03 lab checks are UP, total 9, UP 9, DOWN 0, UNKNOWN 0. Other enabled monitors increase total.
- Search, filter Group, Type and Status; select a summary card to filter. Reset returns to full view.
- Click Details to see complete monitor information.
- Active problems shows DOWN checks only, not unconfirmed transient failures.
- Stop the local Python lab service only (Ctrl+C), leaving NCM running. After three failures, dependent TCP/UDP/HTTP/DNS checks become DOWN; ICMP localhost remains UP. Restart fixture and verify recovery after two successes.
- Pause auto-refresh or stop NCM while page is open. With auto-refresh active, after an unsuccessful request, the page must explicitly show stale snapshot information; it does not declare all monitors UP from cached data. Start NCM again and confirm live status returns.
- Confirm no new check is triggered by clicking browser Refresh; checks follow server engine schedule.

## 6. Source changes
```text
internal/web/
├── web.go
├── web_test.go
└── assets/
    ├── index.html
    ├── dashboard.css
    └── dashboard.js
tests/
└── dashboard.test.js
docs/
└── STEP03_CONNECTIVITY_METHODS.md
```
The HTML/CSS/JS are included in the Go executable using go:embed. The other Step 03 components and lab fixtures are preserved. Configuration still uses SQLite in this step. Read the Step 03 method reference for protocol options and sample monitors.

## Validation status
JavaScript syntax and dependency-free mocked DOM tests passed (counts, filters, search, pagination, details, stale state, health failure/degradation, pause and empty view). HTML/CSS structure and ZIP integrity checked. The database schema is identical to Step 03. No Go compiler or working browser binary is available in the packaging environment, so Go unit test/build and actual browser layout require validation on the target machine. HTTP dashboard assets/headers tests are included for Go. This is a development version, not production-ready without authentication and operational testing.
