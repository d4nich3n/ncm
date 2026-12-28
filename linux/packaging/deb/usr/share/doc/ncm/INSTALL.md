# NCM STEP 09 — Ubuntu installer v0.11.0

Package: ncm 0.11.0-1, Linux amd64 (x86_64).
The application is a compiled, statically linked Go executable. No Go compiler
is needed on the target host. SQLite is embedded. External ping and dig
commands and the migration helper dependencies are installed by apt.

## 0. Session policy v0.11.0

| Role | Idle timeout | Maximum session duration |
|---|---|---|
| Admin | 30 minutes without authenticated requests | 8 hours |
| Operator | Unlimited | Unlimited |

For an Operator, opening another tab, leaving a tab in the background, or
passing eight hours no longer causes time-based logout. Sign out and sign in
once after upgrading: sessions issued by v0.10.2 keep their previous limits
and cannot become unlimited automatically. Admin dashboard polling counts as
activity; the eight-hour maximum still applies. Operator cookies have no fixed
expiry, but closing the browser may remove the cookie. Use Operator for
dedicated 24/7 monitoring stations. Logout, password change, role change,
disable or delete user still revoke the appropriate sessions.

Native SQLite sessions, monitor profiles, sounds, incident history, audit
logs, config and TLS persist normally. History retention remains as configured.
The database migrates automatically to schema 8. No additional configuration field is needed.
Do not confuse this native package with the memory-only Docker runtime.

### Upgrade an existing DEB installation (v0.10.2 -> v0.11.0)

Schedule a short monitoring interruption. From the new extracted installer
directory, stop NCM, make a protected backup, install the new DEB, then
validate before starting. This example assumes the default installed paths.
If config specifies an external database or TLS path, back those up too.

    sudo systemctl stop ncm
    BACKUP="/root/ncm-backup-$(date +%Y%m%d-%H%M%S)"
    sudo mkdir -m 700 "$BACKUP"
    sudo cp -a /etc/ncm "$BACKUP/config"
    sudo cp -a /var/lib/ncm "$BACKUP/data"
    sha256sum -c SHA256SUMS.txt
    sudo apt install ./ncm_0.11.0-1_amd64.deb
    sudo -u ncm /opt/ncm/ncm -config /etc/ncm/config.json -check-ready
    sudo systemctl start ncm
    sudo systemctl status ncm --no-pager

Select No at the package's activation prompt if validating before restart
(default). No re-import or new admin is required. If the existing service
was enabled at boot, the existing enablement remains. Verify schema 8,
integrity and foreign keys, HTTPS, monitors and the new session policy.
Sign out and sign in as Operator to obtain the unlimited session.

For a previous foreground/manual installation, stop the correct NCM process,
back up its project directory including data, config and TLS, then follow
section 2A if migrating to the DEB service for the first time.

## 1. Install (fresh or existing deployment)

Verify architecture with `dpkg --print-architecture` (amd64).
Copy the .deb to the Ubuntu host and install from its directory:

    sudo apt install ./ncm_0.11.0-1_amd64.deb

Installation creates/uses dedicated non-root service user ncm, sets up
directories, installs the systemd unit and writes a default config only if
no config exists. The installer asks whether to enable and start NCM.
Select No (default) on a fresh installation or migration. Noninteractive
installation selects No. Select Yes only when schema 7 or 8, config and an
enabled admin are already present and the previous process is stopped.
If activation is not possible, installation completes and directs you
to setup; choosing Yes never creates an empty database or admin.
The package does not overwrite existing databases, TLS or configurations. If network access is restricted, ensure the dependency
packages are already available from the Ubuntu repositories/cache.

Paths:

* /opt/ncm/ncm — application (also /usr/bin/ncm)
* /etc/ncm/config.json — application configuration (root:ncm, 0640)
* /etc/ncm/tls — TLS files
* /etc/ncm/ca — CA certificate files for monitored targets
* /var/lib/ncm/ncm.db — SQLite database (ncm:ncm, 0600)
* /lib/systemd/system/ncm.service — package-managed systemd unit
* journalctl -u ncm — service logs

## Interactive setup (recommended)

After installing the package, stop the old NCM foreground instance or its
actual service if migrating. Then:

    sudo ncm-setup

The wizard offers Yes/No to import an existing database (with a source
directory), or initialize a fresh one and create the first admin if needed.
It validates schema 7/8 and configuration, displays retention settings, and
asks **Enable and start NCM service now? [y/N]**. No leaves service state
unchanged. Yes validates prerequisites and starts/enables systemd.
Normal startup performs retention cleanup; review the retention beforehand.
The manual equivalents are below. On servers with a restricted ping-group
policy perform the ICMP preflight in section 3 before choosing Yes.

## 2A. Import existing NCM v0.10.2 (schema 7)

Do NOT run -init-db or create an admin in the destination before import.
Stop the old foreground instance with Ctrl+C, or stop its actual service.
Do not kill or stop unrelated services. Ensure no NCM process runs.

    sudo ncm-import-existing "$HOME/projects/ncm_step07"

The importer copies the stopped source DB and surviving WAL/journal into
a private staging directory, uses SQLite's backup API there, validates
schema 7, integrity and foreign keys, copies configured TLS and monitor CA files,
and updates paths in the destination copy only. The existing source
directory, original database, credentials, users, sound BLOBs, settings,
sessions and other retained history are not modified. The helper refuses
to overwrite an existing destination DB, destination TLS/CA files, or a
destination config that is different from the untouched installer template.
If a CA file is missing it aborts and reports the monitor. Existing absolute
and relative ca_file paths are interpreted using the source directory;
the deployed CA files use absolute destination paths.

Keep the source directory as a rollback copy and keep your previous
pre-retention backups. Review output and configuration BEFORE startup:

    sudo -u ncm /opt/ncm/ncm -config /etc/ncm/config.json -init-db
    sudo -u ncm sqlite3 /var/lib/ncm/ncm.db "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
    sudo nano /etc/ncm/config.json

Expected: 7, ok, no foreign-key violations. Retention defaults remain 30
days for both history and Audit Log; the importer preserves any configured
overrides. Set audit_days to 180 before the first normal start if desired.
Normal startup deletes expired history according to these settings.

## 2B. Fresh installation (do not do this if importing existing data)

The default listener is loopback 127.0.0.1:8080. Configure the actual LAN
address and TLS certificate/key issued by your internal CA for remote access.
Use absolute paths to certificate/key; permissions root:ncm, 0640. Keep the
service root directory separate from your own home. Example LAN settings:

    "listen_address": "192.0.2.10",
    "tls_cert_file": "/etc/ncm/tls/ncm.crt",
    "tls_key_file": "/etc/ncm/tls/ncm.key"

Those IP/path values are examples; retain correct JSON comma syntax.
Set up DB and first administrator interactively:

    sudo -u ncm /opt/ncm/ncm -config /etc/ncm/config.json -init-db
    sudo -u ncm /opt/ncm/ncm -config /etc/ncm/config.json -create-admin admin

No default administrator password. Do not use -create-admin on an imported
database. Configure monitoring targets in the web UI after startup.
If accessing over LAN, use HTTPS and trust the issuing CA.

## 3. ICMP and systemd

NCM runs ping for ICMP. Before enabling service, verify that the service user
can use ping with NoNewPrivileges as in the shipped unit:

    sudo systemd-run --wait --collect --pipe -p User=ncm -p NoNewPrivileges=yes /usr/bin/ping -n -c1 -W2 127.0.0.1

If this fails due to permissions, check `id ncm` and
`sysctl net.ipv4.ping_group_range`. Do not switch NCM to root or grant
unrestricted permissions; review the host's ping-group policy first.
Verify IP and port not in use by the old instance; then:

    sudo systemctl enable --now ncm
    sudo systemctl status ncm --no-pager
    sudo journalctl -u ncm -n 50 --no-pager

Open the original HTTPS address after importing. Check version v0.11.0,
monitors, sound, incident history, retention and logins. NCM restarts after
failure, is enabled at boot, and stops on SIGTERM. Browser sound alerts
still require an open authorized browser and sound enabled there.

Service management:

    sudo systemctl stop ncm
    sudo systemctl start ncm
    sudo systemctl restart ncm
    sudo journalctl -u ncm -f

Use systemctl edit ncm for local service overrides rather than editing
the package-managed unit. Edit config as root and restart for changes.
Service is not running as root, has no new privileges, writes only to the
deploy state directory (plus private temporary storage), and cannot access
home paths. Keep monitor CA files in /etc/ncm/ca or readable system paths.

## 4. Updates, removal, rollback

Stop the service, take SQLite backup to a protected directory, and back up
config/TLS before installing newer packages. Install the new package then
review migration and retention notes before restarting. NCM's installer asks the Yes/No activation question again on upgrades. No is
the default; Yes enables/starts only a ready deployment, without restarting
an already active service. Removal stops/disables the unit:

    sudo apt remove ncm

Even purge intentionally leaves runtime configuration, TLS, data and ncm
service account; operator must separately decide whether to remove them.
If rollback to the old source deployment is needed, stop/disable ncm.service
first. The original project is unchanged, but its data will not include
events written after the import. Preserve a backup of the new DB before
switching back. Never run both copies simultaneously on the same port.

## 5. Acceptance status

The package contains the v0.11.0 application, the import helper and
systemd unit. Source migration, importer, package extraction and compiled
binary checks are performed in a temporary workspace. Full apt installation,
the target host's systemd startup and actual UI remain to be validated on
the Ubuntu server. Zabbix monitoring is a separate validation step; /livez
is application liveness, not evidence that all monitored connections are UP.
