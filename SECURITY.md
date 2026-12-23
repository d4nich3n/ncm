# Security

Use a private repository for internal NOC deployments until the source, configuration, dependencies and licensing have been reviewed.

- Never commit real monitoring targets, credentials, session tokens, a live SQLite DB, TLS private keys, uploaded operational audio, logs or production configuration.
- Use HTTPS, restrict inbound access to authorized NOC networks, and use a dedicated non-root service account.
- Keep Admin accounts for management. Use a dedicated Operator account on the 24/7 display; unlimited Operator sessions should only be used on trusted and physically secured workstations. Revoke affected accounts or change their credentials if a device or session is compromised.
- Report vulnerabilities privately to the repository maintainer. Avoid posting sensitive environment details or credentials in public issues.

No default administrator password is shipped. The administrator password must be set interactively during initialization.
