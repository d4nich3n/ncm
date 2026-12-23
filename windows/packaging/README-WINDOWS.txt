NOC CONNECTIVITY MONITOR (NCM)
STEP 09 - Windows x64 edition | Application v0.10.3 | SQLite schema 7
===================================================================

TARGET
------
Windows 10/11 x64 or Windows Server x64 (modern supported releases).
No Go installation, SQLite DLL, dig, or Linux ping package is required.
Windows PowerShell is used for the installation scripts.
This is a ZIP-based production installer; ncm.exe is the actual native executable.
Application source code is delivered separately in NCM_Windows_Source_v0.10.3.zip.
The executable is not code-signed. Verify SHA256SUMS.txt before use.
Real Windows service/ICMP/browser validation is still required on the
target Windows machine; the executable was cross-built on Linux.

SESSION POLICY v0.10.3
----------------------
Admin: 30 minutes without authenticated requests; absolute maximum 8 hours.
Operator: no idle timeout and no maximum duration for new logins.
Dashboard polling counts as activity for Admin. Operator can leave the tab
in the background, switch tabs or run a dedicated 24/7 display indefinitely.
The Operator browser-session cookie has no fixed expiry; closing the browser
may clear it. Sign out and sign in once after upgrading to enable the new
policy; old tokens retain their original deadline and cannot become unlimited.
Logout, password change, role change, disabling/deleting a user still revoke
the affected sessions. Sessions and other native SQLite data are persistent
through service restart; history/audit retention remains as configured.
No new config fields or database migration required (schema 7).

UPGRADE EXISTING v0.10.2 INSTALLATION
-----------------------------------
Windows Service:
1. Extract the new ZIP into a separate folder. Verify the binary checksum:
       Get-FileHash .\ncm.exe -Algorithm SHA256
   Compare the result with SHA256SUMS.txt.
2. In an elevated PowerShell: Stop-Service NCM
3. Back up C:\ProgramData\NCM to a private location, including config,
   database, TLS and any configured external paths. Keep original ACLs.
4. Run the new Install-NCM.cmd as administrator. Approve the update while
   preserving data. Retain your existing intended startup type at the prompt.
   Choose No when asked to start the service if you want to check first.
5. Start-Service NCM; Get-Service NCM
6. Open the existing HTTPS URL. Sign out and sign in as Operator again.

Portable:
1. Extract the new installer to a separate folder. Verify SHA256SUMS.txt.
2. Stop the old foreground NCM gracefully with Ctrl+C.
3. Back up its entire folder, including the old executable, database,
   config, TLS and configured external files.
4. Replace ONLY ncm.exe with the new one from the installer.
5. Run Start-NCM.cmd in the existing folder or the original launch command.
6. Sign out and sign in as Operator again. Do not create another database
   or overwrite the original config/TLS.

OPTION A - PORTABLE (no installation or service)
------------------------------------------------
1. Extract the whole ZIP to a writable folder, e.g. C:\NCM.
2. Open Setup-NCM.cmd normally (not from inside the ZIP).
3. Answer Yes to generate a fresh self-signed TLS certificate.
4. Enter your administrator username (default: admin), password and
   confirmation. The password must be at least 12 characters.
   There is no predefined password.
5. At "Start NCM now in this console?" answer Yes or No.
6. Open https://127.0.0.1:8080 in a browser.
7. For later starts, double-click Start-NCM.cmd. Use Ctrl+C for graceful
   shutdown. Portable config, database and TLS remain in the extracted
   folder. Keep the folder private; portable files inherit its ACLs.

OPTION B - INSTALL WINDOWS SERVICE (recommended for monitoring 24/7)
------------------------------------------------------------------
1. Extract the entire ZIP.
2. Right-click Install-NCM.cmd -> Run as administrator.
3. Generate the TLS certificate and create an initial administrator
   if this is a fresh setup. Existing files are preserved.
4. Register NCM as a Windows Service? [Y/n]
   Yes = register service NCM, running as LocalService.
   No  = application/configuration installed without a service.
5. Start NCM automatically when Windows boots? [y/N]
   Yes = Automatic service startup. No = Manual startup.
6. Start NCM service now? [y/N]
   Yes = start now. No = leave stopped.
7. Open https://127.0.0.1:8080.

The service is not started without your approval. An active NCM service
or process blocks setup/update; stop it yourself before continuing.
The installer does not automatically create an inbound firewall rule.

INSTALLATION FILES
------------------
C:\Program Files\NCM\ncm.exe
C:\ProgramData\NCM\config.json
C:\ProgramData\NCM\data\ncm.db
C:\ProgramData\NCM\tls\ncm.crt
C:\ProgramData\NCM\tls\ncm.key
C:\ProgramData\NCM\logs\ncm.log

ProgramData is normally hidden. Use its full path in File Explorer.
Service logging is appended; a log larger than 10 MiB is rotated on a
subsequent service start. Audit-log retention is separate from this log.
Default installed permissions: Administrator and SYSTEM have full
access; LocalService can read config/TLS and write data/logs.
If you use custom external paths, grant the service account the needed
permissions yourself. Do not expose database or private key to others.

SERVICE CONTROL (elevated PowerShell)
-------------------------------------
Get-Service NCM
Start-Service NCM
Stop-Service NCM
Restart-Service NCM
Set-Service NCM -StartupType Automatic
Set-Service NCM -StartupType Manual
Get-Content "$env:ProgramData\NCM\logs\ncm.log" -Tail 50

To update, stop the service, back up config/data/TLS, then run new
Install-NCM.cmd as administrator. The installer retains those paths and
keeps the previous ncm.exe as ncm.exe.previous. No data deletion option
is provided by the installer.
Uninstall-NCM.cmd (run as administrator) offers service removal and
binary removal separately. It deliberately leaves ProgramData intact.

CONFIGURATION
-------------
Edit config.json in the chosen installation folder. Save UTF-8 without
a byte-order mark (BOM). Restart NCM to apply changes.
The default config uses HTTPS on localhost (127.0.0.1), port 8080,
20 concurrent checks, a SQLite database on a local disk, 30 days of
history, 30 days of audit log, and 24-hour cleanup interval.
Change retention.audit_days to 180 if required for DC audit.
Do not change history_days above 30 for the requested policy.
Normal service startup performs retention cleanup, including after
migration. Preserve a backup if older historical records are required.

LAN ACCESS
----------
If you need other NOC computers to access NCM, change listen_address
to the Windows machine's actual LAN IP, then configure a certificate
whose SAN includes that IP or the DNS name used by your clients.
For a new self-signed certificate, stop NCM and move the old cert/key
to secure backup paths before using -generate-tls again. The generator
will not overwrite existing files. It includes localhost, computer
hostname and a specific configured listen IP (not a wildcard address).
Prefer organizational CA certificates in production.
Compare the printed certificate SHA-256 fingerprint over a trusted
channel before trusting it. Do not broadly disable TLS verification.
Only permit the chosen TCP port on Windows Firewall for authorized NOC
subnets. Do not open the application to the public Internet.

MIGRATION FROM UBUNTU NCM v0.10.2
--------------------------------
1. Back up Ubuntu config, database and TLS. Create a consistent
   SQLite backup, for example on Ubuntu:
       sqlite3 data/ncm.db ".backup '/path/to/ncm-backup.db'"
   Check the backup with PRAGMA integrity_check and foreign_key_check.
   A live raw copy of ncm.db without WAL can lose recent changes.
2. Stop the Windows NCM instance/service before replacing its database.
   Preserve its original data directory as a backup. Use the consistent
   backup as data/ncm.db in the Windows NCM directory; remove no live WAL
   or SHM files. Use a new empty data directory for the copied DB.
3. Keep Windows config.json; transfer settings selectively (listen IP,
   port, retention, etc.). Do not copy Linux-only certificate/CA paths.
   Reuse the existing NCM user credentials. Monitor definitions, sounds
   stored in the database, incidents and audit data travel with it.
4. Run the setup script again or initialize and check manually:
   & "C:\Program Files\NCM\ncm.exe" -config "C:\ProgramData\NCM\config.json" -init-db
   & "C:\Program Files\NCM\ncm.exe" -config "C:\ProgramData\NCM\config.json" -check-ready
5. Review targets referencing localhost/127.0.0.1: they now point to
   Windows, not the Ubuntu server. Review MQTT password environment
   variables, custom CA paths and source-IP firewall rules.
6. Start only one production NCM if concurrent duplicate monitoring is
   undesirable. Keep the Ubuntu instance/backup for rollback.

COMMANDS (portable, PowerShell in the extracted directory)
----------------------------------------------------------
.\ncm.exe -config config.json -init-db
.\ncm.exe -config config.json -generate-tls
.\ncm.exe -config config.json -create-admin admin
.\ncm.exe -config config.json -reset-admin-password admin
.\ncm.exe -config config.json -check-ready
.\ncm.exe -config config.json

Windows edition preserves all ten monitoring check types: ICMP,
TCP port, TCP request, UDP request, HTTP/HTTPS, HTTP content, custom
HTTP request, DNS, TLS certificate, MQTT.
ICMP uses the native Windows ICMP API (IPv4/IPv6); DNS uses direct
UDP/TCP queries on the chosen resolver and port. Existing monitor
settings are preserved. Sound alert playback occurs in the browser
when monitoring pages are open and audio has been enabled/unlocked;
the service itself does not play workstation audio. Down-only sound,
incident history, transient failures, flapping and admin-only deletion
are retained.

VALIDATION
----------
Test first on a non-production Windows machine:
- Portable setup, HTTPS login, create an ICMP local monitor.
- Test TCP/DNS monitor and verify status UP, DOWN and recovery.
- Create short transient failure; confirm transient history.
- Register service, start/stop/restart and verify service log.
- Confirm the service starts after reboot only if Automatic was chosen.
- Confirm sound selection and down-only browser audio.
- Confirm migration on a database backup before production cutover.

Dependency license notices are included; application build source is separate. Linux-targeted
source tests for common functionality/DNS/SQLite passed. Windows
binary architecture and package integrity were checked; Windows
runtime and PowerShell scripts have not been executed on a Windows host.
