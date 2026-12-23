# Changelog

## v0.10.3 / v0.10.3-docker.1

- Admin sessions retain a 30-minute inactivity timeout and eight-hour maximum lifetime.
- New Operator sessions have no time-based timeout; logout, password and role changes, account disable/deletion still revoke sessions.
- Linux and Windows preserve existing session deadlines for pre-upgrade tokens. Sign out and sign in to receive the new Operator policy.
- Docker preserves profiles, groups, accounts, sounds, config and TLS but keeps runtime incidents, history, audit and sessions in memory and disables Docker container logging.
- SQLite schema remains 7.
- Installer/source separated by platform; Windows service and Linux DEB setup support explicit Yes/No service activation.
- GitHub source import: sanitize example addresses for repository sharing. No functional application redesign.

## v0.10.2

- Admin-only permanent monitor/user deletion; group safeguards.
- Separate incident and audit retention policies.
- Incident table and filtering/sorting refinements.
- Per-monitor DOWN-only sound selection; custom sound library.
