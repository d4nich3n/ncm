# NOC Connectivity Monitor (NCM) — STEP 08
**v0.8.0 | Go 1.22+ | Ubuntu Server | Agentless**

This is Step 05 plus authentication, Admin/Operator authorization, user management,
session control, audit log, HTTPS and manual checks on existing enabled monitors.
Steps 06 and 07 (incident-history UI/acknowledgment and browser audio alert) are
not included; they will be implemented later. Existing scheduled probes,
configuration, live dashboard and incident storage remain available.

## 1. Stop Step 05 and prepare Step 08

Stop the process gracefully (Ctrl+C for a foreground process, or stop its
actual systemd service if installed). Do not overwrite Step 05 files.

```bash
mkdir -p ~/projects
unzip NCM_STEP08_v0.8.0.zip -d ~/projects
cd ~/projects/ncm_step08
```

On Ubuntu, Go 1.22+, gcc, libc development headers and SQLite CLI are needed.
The earlier Steps already required Go and CGO. If any of these packages are missing:

```bash
sudo apt install build-essential sqlite3 openssl unzip
go version
go mod tidy
go fmt ./...
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -o bin/ncm ./cmd/ncm
```

The new dependencies are x/crypto (bcrypt) and x/term (hidden CLI password input).
These need normal Go module access at build time. No Node.js or desktop GUI is
required on Ubuntu. Optional Node.js development checks: `node --test tests/*.test.js`.
The same SQLite C compiler warnings seen in prior steps may still appear. A
nonzero test exit or compile error must be investigated before running NCM.

## 2. Back up the Step 05 database and migrate a copy

Check the actual previous database_path before using the example. Do not copy a
live WAL database using plain cp. Stop Step 05 first, then use SQLite backup.

```bash
cat ~/projects/ncm_step05/config.json
mkdir -p data
chmod 700 data
test -f ~/projects/ncm_step05/data/ncm.db && test ! -e data/ncm.db && sqlite3 ~/projects/ncm_step05/data/ncm.db ".backup 'data/ncm.db'"
```

If no existing database is needed, omit the backup; initialization starts empty.
If you changed database_path earlier, substitute the correct source file.
If the Step 08 database already exists, do not overwrite it or repeat the backup;
inspect it first.

```bash
./bin/ncm -config config.json -init-db
chmod 600 data/ncm.db
sqlite3 data/ncm.db 'PRAGMA user_version; PRAGMA integrity_check;'
sqlite3 data/ncm.db '.tables'
sqlite3 data/ncm.db 'SELECT COUNT(*) AS monitors FROM monitors; SELECT COUNT(*) AS incidents FROM incidents;'
```

Expected schema version = 4, integrity_check = ok. Tables include monitors,
monitor_groups, incidents, users, sessions and audit_log. The existing v3
monitor/group/incident tables are not dropped or replaced. Keep the original
Step 05 database as rollback: do not open schema v4 with the old binary.

## 3. Create the first Admin

Use the Linux terminal, not a browser. Choose your own strong unique password
(minimum 12 characters, maximum 72 UTF-8 bytes). No default password exists.

```bash
./bin/ncm -config config.json -create-admin admin
```

Enter and confirm the password. Input is hidden. This command is valid only when
no users exist. For recovery of an existing enabled Admin, stop NCM and run:

```bash
./bin/ncm -config config.json -reset-admin-password admin
```

Password reset revokes all sessions for that user. Run CLI only as the trusted
OS account that owns the SQLite database. No account hard deletion; disable it.

## 4. Configure HTTPS for the NOC LAN

Default config stays on 127.0.0.1. LAN listening is rejected unless both TLS
certificate and key are configured. The example assumes server IP 192.0.2.10
and port 8080, as in Step 05. Use the server's real IP and keep previous
concurrency settings as appropriate.

For production, use a cert signed by your internal trusted CA, with a SAN
matching the address/hostname entered in the browser. For a secured test,
a self-signed certificate can be generated as follows:

```bash
mkdir -p tls
chmod 700 tls
umask 077
openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 365 \
  -keyout tls/ncm.key -out tls/ncm.crt \
  -subj "/CN=192.0.2.10" -addext "subjectAltName=IP:192.0.2.10"
chmod 600 tls/ncm.key
openssl x509 -in tls/ncm.crt -noout -fingerprint -sha256 -subject -ext subjectAltName
cp config.lan.example.json config.json
nano config.json
```

The config example assumes the copied DB at data/ncm.db. Never overwrite a
custom live config without checking the previous database path and port.
Trust the verified certificate on the Windows admin PC (or deploy an internal
CA-signed certificate) before entering credentials. Compare the certificate
fingerprint over a trusted channel. A self-signed certificate is not
automatically trusted; do not ignore browser certificate errors. Keep the
private key only on the server, readable only by the NCM OS account. Limit
port 8080 to your authorized NOC network. Do not expose NCM to the internet.
This release assumes direct TLS; reverse-proxy TLS termination is not supported.

## 5. Run and test

```bash
./bin/ncm -config config.json
```

Open **https://192.0.2.10:8080/** in the Windows browser (no desktop on Ubuntu and
no SSH tunnel needed for the web UI). Login as your new Admin.

- Dashboard and Active problems show the migrated monitor data.
- Monitors and Groups open normally from the LAN.
- Users: create an Operator, edit the role/status/reset password, disable user.
- Audit log: shows login/logout, configuration actions and manual test requests.
- My account: change password (revokes all sessions, then sign in again).
- Dashboard → Details → Test connection: one saved enabled monitor check;
  no change to scheduled results or incident state.

The unauthenticated /livez endpoint reveals only process liveness, not monitor
counts or state. /healthz and /api/status now require a valid session.

```bash
curl --cacert tls/ncm.crt https://192.0.2.10:8080/livez
curl -i --cacert tls/ncm.crt https://192.0.2.10:8080/api/status
```

Expected first response {"status":"ok"}; second HTTP 401 without session.

## 6. Roles

| Permission | Admin | Operator |
|---|---|---|
| Dashboard / Active problems / system health | Yes | Yes |
| Test saved enabled monitor | Yes | Yes |
| Add/edit/enable/disable/archive/restore monitor | Yes | No |
| Test draft monitor with custom message | Yes | No |
| Manage groups, reload engine | Yes | No |
| Create/edit/disable/reset users | Yes | No |
| View audit log | Yes | No |
| Change own password / logout | Yes | Yes |

Authorization is enforced on the server, not just menu visibility. Admins cannot
disable or demote their own account, or disable the last enabled admin.
The final future alert and acknowledgment controls are not part of this release.

## 7. Session and audit behavior

- bcrypt cost 12; random 256-bit session token, only SHA-256 digest stored.
- HttpOnly, SameSite Strict cookies; Secure flag on HTTPS.
- Since v0.10.3: Admin maintains 8-hour maximum and 30-minute inactivity
  timeout (dashboard polling counts as activity). New Operator sessions
  have no idle or absolute deadline and use a browser-session cookie.
  Legacy cookies/sessions keep their old limits; sign in again to apply
  the new policy. Native installations retain sessions in SQLite.
- Logout, account disable, role change, password reset revoke sessions.
- Same-origin JSON plus custom request header required for mutations.
- Login rate limited to 10 attempts per source IP per 5 minutes, 2 concurrent
  password operations per process; limits reset at server restart. Source IP
  uses the direct network peer (not forwarded headers).
- Audit retains records in SQLite, newest first, 200/page; no automated retention.
  Audit captures action, actor, route/target ID, HTTP outcome and source IP;
  no passwords, cookie tokens or actual request/response payloads. HTTP 200 on
  a manual test means the API completed, not necessarily that the connection
  passed. Successful user creation includes a username-specific event.
- Action and audit writes are separate transactions; auditing is best effort.
  If the audit write fails, the error is logged to the server journal. This
  is not immutable or externally centralized compliance-grade auditing.
- Anyone with file-level access to the DB/private key must be trusted. Monitor
  protocol options may contain secrets, as in Step 05; SQLite is not encrypted.

## 8. Acceptance checklist

1. HTTPS loads; login with Admin and create Operator.
2. Operator sees dashboard, problems, system health, My account; no configuration.
3. From the Operator browser, /manage/monitors and /api/admin/users return 403.
4. Admin creates/edits/enables a test monitor and it appears in dashboard.
5. Admin and Operator can test an existing enabled monitor from Details.
6. Logout, then /api/status returns 401. Re-login works.
7. Disabling Operator from Admin invalidates its existing session.
8. Audit shows logins, administrative changes, logout and test requests.
9. Compare prior monitor and incident counts and verify schema v4.
10. Run Go tests on your Ubuntu host before production deployment.

## Notes

Go compiler was unavailable in the artifact preparation environment. The
source includes Go tests for migration, roles, session revocation, TLS/HTTP
rules and API access, but they must be compiled and executed on Ubuntu.
The existing JavaScript mock tests and SQLite migration/integrity checks
were executed successfully. Browser visual/real HTTPS testing on your actual
NOC host remains necessary. Test on a copied database before replacing Step 05.
