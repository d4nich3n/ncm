# NOC Connectivity Monitor (NCM) — STEP 05
**Version 0.5.0 | Ubuntu Server 24.04 | Go 1.22+ | Agentless**

## Features
- Monitors page: add, edit, enable/disable, archive, restore, search, group/status filter and pagination.
- Groups page: create, rename and delete empty groups; Default is protected.
- Protocol-specific form for all ten Step 03 monitor types. Configure ASCII/HEX, CR/LF/CRLF, exact/contains/regex/any match, TCP frame boundary, HTTP methods, headers/status, DNS, TLS and MQTT.
- Test once: one probe without saving a monitor or creating an incident. Manual test maximum timeout 10 seconds, two simultaneous tests.
- Immediate runtime configuration reconciliation without restarting NCM. Only changed or removed workers are stopped; unchanged workers retain their state. Affected workers can briefly appear UNKNOWN when a new worker starts.
- Archive instead of irreversible deletion. Archived monitor names remain reserved; Restore returns the monitor to Disabled, requiring explicit Enable.
- On disable/archive/endpoint or protocol-options change, an open incident is closed administratively (closed_at_ms, closure_reason), not falsely recovered. The recovered_at_ms column remains exclusively for successful recovery.
- Existing incidents are preserved; version 3 adds historical monitor name/group/type/host/port snapshot fields. For pre-upgrade incidents these fields are backfilled from the current monitor configuration, which may not reconstruct older manually edited values. Open incidents for already-disabled monitors are administratively closed at migration time, with reason monitor_disabled_before_upgrade (actual prior disable time is unknown).
- Dashboard remains accessible as in Step 04, no monitoring agent required on target.

## IMPORTANT: Temporary management access restriction
Full authentication and Admin/Operator roles are planned for Step 08. The Step 05 configuration API is restricted to loopback connections and loopback HTTP Host values, with same-origin JSON mutation requests. Do not place it behind a reverse proxy exposing loopback access or make it publicly accessible. This is not a substitute for authentication. Read-only dashboard can still be accessed from a trusted management LAN with firewall restrictions. For configuration, use SSH forwarding to Linux Ubuntu Server from your admin Windows PC; Ubuntu Desktop is NOT needed.

Default config binds 127.0.0.1:8080. If previous config used 0.0.0.0:8080, it will continue to allow read-only LAN dashboard. If binding only to a specific LAN IP, the SSH tunnel to loopback will not work; use 127.0.0.1 or 0.0.0.0, and restrict the latter with firewall.

## 1. Prepare
Stop the existing NCM Step 04 process with Ctrl+C (or stop its existing service, if applicable). Keep its database and source. Copy ZIP to Linux and extract from the ZIP location:
```bash
mkdir -p ~/projects
unzip NCM_STEP05_v0.5.0.zip -d ~/projects
cd ~/projects/ncm_step05
```
No new Linux package or Go module dependency is required, provided Step 03/04 already works.

## 2. Build and test
```bash
go mod tidy
go fmt ./...
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -o bin/ncm ./cmd/ncm
```
Optional concurrency check on supported Linux host:
```bash
CGO_ENABLED=1 go test -race ./...
```
Optional JS development tests if Node.js is already installed:
```bash
node tests/dashboard.test.js
node tests/manage-model.test.js
node tests/manage-ui.test.js
```
Node.js is not needed to run NCM.

## 3. Preserve database and configuration from Step 04
Inspect Step 04 config, then retain its web port, listen address and concurrency settings if desired:
```bash
cat ~/projects/ncm_step04/config.json
nano config.json
```
Keep the Step 05 database_path as "data/ncm.db" to migrate a COPY, not the existing Step 04 DB. If Step 04 used a custom path, use that as the source in the following .backup command.
```bash
mkdir -p data
chmod 700 data
test -f ~/projects/ncm_step04/data/ncm.db && test ! -e data/ncm.db && sqlite3 ~/projects/ncm_step04/data/ncm.db ".backup 'data/ncm.db'"
```
If no previous DB exists, skip copy. Do not overwrite an already-initialized Step 05 database. Only one NCM instance should monitor the same intended target set.
```bash
./bin/ncm -config config.json -init-db
chmod 600 data/ncm.db
sqlite3 data/ncm.db 'PRAGMA user_version;'
sqlite3 data/ncm.db '.tables'
```
Expected version 3; tables: incidents, monitor_groups, monitors. Step 04 DB remains unchanged.

## 4. Run NCM
```bash
./bin/ncm -config config.json
```
Check version from another Linux terminal:
```bash
curl -fsS http://127.0.0.1:8080/healthz
```
Version expected 0.5.0. If web port is customized, change 8080 in all examples. To use the LAN dashboard, keep firewall limited to a trusted NOC management network.

## 5. Open management interface from Windows
On the Windows admin PC, open PowerShell and run (edit server IP/username as appropriate):
```powershell
ssh -N -L 18080:127.0.0.1:8080 noc@192.0.2.10
```
Keep the SSH connection open. Browse http://127.0.0.1:18080/manage/monitors or select Monitors and Groups from sidebar. Read-only LAN dashboard still works at http://192.0.2.10:8080 if the application is configured to listen on LAN and firewall permits it. Direct LAN management is intentionally rejected until proper authentication is implemented.

## 6. Configure groups and monitors
1. Groups → Add group → name (example: Database Production) → Save.
2. Monitors → Add monitor.
3. Enter monitor name, group, type, target and port. HTTP expects a complete HTTP/HTTPS URL and no separate port; ICMP no port. Standard DNS port 53, TLS 443, MQTT 1883 can be customized.
4. Interval, timeout, failure and recovery threshold are configured independently.
5. Protocol options change based on type. For a TCP echo:
   - Send format ASCII, Send message PING, expected PONG, Exact match.
   - If target requires CRLF, choose Append terminator CRLF.
   - For response ending in CRLF, choose Delimiter, enter the literal escaped string \r\n (backslash r, backslash n); delimiter is removed before comparison.
   - For binary fixed-length response choose HEX and Fixed byte length. Contains or regex requires explicit TCP frame boundary.
6. Test once sends one request without saving or incident history. It requires valid draft config and a safe authorized test target. A success does not guarantee future success.
7. Save monitor. If Enabled, it begins scheduled checks without restarting NCM. Check Dashboard.
8. Edit, Disable, Enable, Archive and Restore from actions. Archive retains history and reserves name; Restore does not enable automatically.
9. Group rename updates all monitor assignments, retaining group ID. Empty group deletion is allowed only if no monitors (including archived) are assigned. Default cannot be renamed/deleted.

For HTTP custom methods and TCP/UDP payloads, choose dedicated health/echo messages. Never use business transaction payload or write methods against live data without a dedicated safe testing endpoint. MQTT uses dedicated test topic with a random suffix, subscribe/publish with no retain; if credential fields are needed, use a password environment variable and TLS. See docs/STEP03_CONNECTIVITY_METHODS.md for protocol details. Do not store credentials in URL, HTTP headers or durable options JSON. Sound name remains as stored; alert sound management is planned for Step 06.

## 7. Verify Step 05
- Create a group and one Ping monitor to 127.0.0.1, save enabled. Dashboard should show a new UP monitor without NCM restart.
- Add TCP monitor for an authorized local service and use Test once.
- Edit interval/target, verify dashboard reflects new configuration.
- Disable and re-enable, verify monitor disappears from /api/status while disabled and returns when enabled.
- Archive and restore; check archived filter and retained history.
- Verify Groups count and rename. Attempt to delete a non-empty group; UI/server must refuse.
- Stop/start local lab fixture if using STEP03 LAB monitors and confirm DOWN/UP.
- If a configuration was saved but runtime reconciliation failed, use Reload engine in Monitors/Groups. If it still fails inspect server log, correct invalid enabled config, or restart NCM; do not repeatedly add duplicates.
- Direct LAN /api/admin access should return 403. Through SSH tunnel management should work.

## Database notes
Schema v3 adds monitor_groups, archived_at_ms, incident administrative closure and incident target snapshots. Monitor record ID is preserved, including archive/restore. Group rename cascades assignments. One open incident index uses both recovered_at_ms and closed_at_ms. A raw query for unresolved incidents must use both columns IS NULL. History UI and acknowledgements remain Step 07.
The Step 03 example SQL files were updated to create their required group. Do not manually import example data to production DB.

## Validation
Python SQLite v2→v3 migration, group rename and constraints, administrative closure, unique incidents, historical snapshots, sample SQL, and integrity checks passed. JavaScript syntax, dashboard mock, protocol form serialization and management mock interactions passed locally. Go source, dynamic engine/API/database tests are included, but Go compiler and a working browser binary are unavailable in packaging environment; actual Go compile, unit/race tests and browser visual verification still need to be performed on the target server/admin PC. Step 05 is not production-ready until authentication, operational testing and remaining steps are complete.
