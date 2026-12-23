# NCM — NOC Connectivity Monitor

Agentless connectivity monitoring for data centers and network operations centers. NCM uses a Go backend, web dashboard and embedded SQLite, with configurable per-target checks, visual status and DOWN-only browser sound alerts.

**Current release:** v0.10.3 (Windows/Linux); v0.10.3-docker.1 (Docker).

## Features

- ICMP, TCP port and request, UDP request, HTTP/HTTPS, HTTP content and custom requests, DNS, TLS certificate and MQTT checks.
- Configurable per-monitor interval, timeout, failure/recovery thresholds, groups and sound assignment.
- Confirmed incidents, recovery history, transient failures, flapping detection and CSV export.
- User accounts, Admin/Operator roles, HTTPS, password changes, acknowledgments and audit events.
- Admin: 30-minute inactivity limit (authenticated requests, including automatic polling, count as activity), absolute eight-hour session limit.
- Operator: no idle/absolute session timeout for new logins; a browser-session cookie may be discarded on browser exit. Logout, changes to credentials or role, disabling/deleting a user revoke affected sessions.
- Separate history and audit retention settings for native deployments.

## Deployment choices

| Platform | Release | State and data |
|---|---|---|
| Linux amd64 / Ubuntu | 0.10.3 | SQLite persistent data including history, audit and sessions; systemd service or direct launch |
| Windows x64 | 0.10.3 | SQLite persistent data; portable executable or Windows Service |
| Docker (Linux amd64) | 0.10.3-docker.1 | Monitor profiles, groups, accounts, sounds, config and TLS stored persistently; incident/history/audit/session runtime in RAM; Docker logging driver none |

The three source trees are currently maintained independently, rather than sharing a unified Go module. This repository imports the previously released source versions without a major refactor. Environment-specific IP examples and UI placeholders have been replaced with documentation-only IP addresses for repository sharing. Replace the documentation addresses with real target addresses in deployed configurations. The binaries from the original releases were built before this sanitization; rebuild from these sources before publishing installers publicly.

## Repository layout

```text
ncm/
├── README.md
├── CHANGELOG.md
├── SECURITY.md
├── .gitignore
├── linux/           # Go source, tests, DEB packaging
├── windows/         # Go source, tests, Windows installer scripts
└── docker/          # Go source, tests, Docker packaging
```

Each directory contains its own `go.mod` and `go.sum`. Development instructions:

| Platform | Build guide | Installation guide |
|---|---|---|
| Linux | [BUILD.md](linux/BUILD.md) | [README](linux/packaging/deb/usr/share/doc/ncm/README_NCM_Linux_v0.10.3.md) |
| Windows | [BUILD.md](windows/BUILD.md) | [README](windows/packaging/README_NCM_Windows_v0.10.3.md) |
| Docker | [BUILD_DOCKER.md](docker/BUILD_DOCKER.md) | [README](docker/packaging/README_DOCKER.md) |

The platform-specific READMEs and Step documentation retain the historical development record; follow the latest installation guide for current deployment.

### Development/test quick start

Requires Go, a C compiler for Linux and Docker builds, and Node.js for UI tests. From the repository root:

```bash
(cd linux && CGO_ENABLED=1 go test ./...)
(cd windows && CGO_ENABLED=0 go test ./...)
(cd docker && CGO_ENABLED=1 go test ./...)
```

The Windows logic tests can run on Linux; complete Windows service, ICMP and installer acceptance must be performed on a Windows host. See each build guide for compilation and packaging. Use a dedicated non-production environment for validation.

## Releases

Publish compiled installers separately as GitHub Release assets instead of committing binaries to Git. For a release (v0.10.3), provide the Linux ZIP containing the DEB, Windows installer ZIP, and Docker installer ZIP (label the Docker edition clearly as v0.10.3-docker.1). Include checksums and installation notes. Never include a live SQLite database, TLS private key, account credentials, production configuration or logs.

## Licensing

A project-level open-source license has not been selected. Third-party dependencies have their own licenses and notices under the platform packaging directories. The repository owner should choose a project license before distributing the software as open source.

## Status

The previous platform builds passed local application/UI/database tests; the Windows binary was cross-compiled. Production deployment on a target Windows/Ubuntu system and Docker Engine installation still require acceptance testing. This source-only repository package is not an installer.
