# NOC Connectivity Monitor – v0.9.1 (Step 06 UI revision)

This is a UI-only follow-up to v0.9.0. The existing incident management,
monitoring engine, SQLite schema **v5**, authentication, users, and HTTPS are
unchanged. No new database migration or configuration is required.

## Changes
- Shared compact sidebar styling across Dashboard, Incidents, Configuration
  and Account pages, with a consistent set of local SVG menu icons.
- Collapse/expand navigation. A compact 72px rail gives the monitoring table
  more horizontal space. The preference is saved in the browser (localStorage).
- Desktop and mobile-specific layout. System health and Active problems remain
  dashboard functions and are reachable directly from other pages.
- NCM favicon in the browser tab. Icons are local and embedded into the Go
  binary: no external web/CDN dependencies.
- Version displayed as v0.9.1.

## Safe upgrade from working Step 06 v0.9.0
This is a full source archive, placed in a separate directory for building.
Follow these commands without changing the running database or certificates.
Upload the ZIP to ~/projects.

### 1. Extract/build (leave old app running)
```bash
cd ~/projects
unzip NCM_STEP06_v0.9.1.zip
cd ncm_step06_ui
go mod tidy
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -buildvcs=false -o bin/ncm ./cmd/ncm
```

If test/build fails, stop and investigate. Do not copy a failed/missing binary.

### 2. Stop old app, preserve and replace only its binary
Stop the running app (Ctrl+C if foreground, or stop its actual service).
From the existing live Step 06 directory, use:

```bash
cd ~/projects/ncm_step06
test ! -e bin/ncm-v0.9.0 && cp -p bin/ncm bin/ncm-v0.9.0
cp ~/projects/ncm_step06_ui/bin/ncm bin/ncm
./bin/ncm -config config.json
```

Make sure the backup command succeeds before copying. The working
config.json, data/ncm.db and TLS files stay in ncm_step06.
No -init-db or schema migration is required.

### 3. Verify
Open previously configured HTTPS URL and use Ctrl+F5. Check:
- version v0.9.1 and favicon
- all menus are visible with icons and highlight the active page
- collapse and expand button; preference persists on navigation
- Admin configuration routes remain accessible only to Admin
- monitoring and incident histories still show existing records

The favicon does not change certificate trust. If the browser shows
"Not secure", address the certificate trust/SAN issue separately.

### Rollback
Stop the process, restore the backed-up binary, and run again.
```bash
cd ~/projects/ncm_step06
cp -p bin/ncm-v0.9.0 bin/ncm
./bin/ncm -config config.json
```
Both versions use schema v5. No database rollback is necessary for this UI-only
revision.

## Optional developer checks
```bash
node --test tests/*.test.js
python3 tests/migration_v5_test.py
```

The previous release's full Step 06 upgrade and acceptance test instructions
are retained in docs/STEP06_INCIDENTS.md.
