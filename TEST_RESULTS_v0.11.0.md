# NCM v0.11.0 validation

- Go unit/integration tests (`go test ./...`): PASS for Linux, Docker and Windows source modules (executed on Linux).
- Node.js DOM/mock tests: PASS for all three modules, including default-enabled sound, blocked autoplay retry, preference saving, queue and filtering.
- Multi-group lifecycle: PASS for multiple memberships, parent aggregation without duplicate monitors, same child label under different parents, maximum hierarchy level, deletion safety, rename, event snapshot and reassignment.
- Docker v7 profile migration, hierarchy and membership persistence on restart: PASS; runtime incident history still in memory only.
- Direct migration using original supplied v0.10.3 Linux DEB executable and v0.10.3-docker.1 executable, then new binaries: PASS on temporary sample databases; schema version, integrity, FK check, monitor, group, users, sound setting and native incident history verified.
- Linux installer helper tests including import, rollback protection and debconf: PASS (11 tests).
- Linux and Docker amd64 static ELF build: PASS; Windows amd64 PE cross-build: PASS.
- Remaining acceptance tests: real browser autoplay behavior, actual Ubuntu systemd service installation/upgrade, Docker Engine image/container deployment, Windows Service / native ICMP on Windows, and production-scale monitoring. Do these on staging first. No production server or live profile database was changed.
