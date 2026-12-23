# NCM Step 07 UI revision — v0.10.1

Step 09 is postponed. This is a maintenance release on top of working
v0.10.0, retaining schema v6 and DOWN-only sound alerts.

## Acceptance checklist
1. In Monitor Management, choose group LAB. All four cards must reflect
   only that group and any selected search/status filter. Matching monitors
   = Enabled + Disabled + Archived. Archived is zero when Current monitors
   excludes archived records; choose Archived or All to include them.
2. In Dashboard, combine group + type + search + status. Matching monitors
   = UP + DOWN + UNKNOWN. Sidebar Active problems remains a global count
   and does not change with filters.
3. Click a sortable column twice and verify asc/desc arrows. Use Schedule,
   Check time, duration, episode counts, sound size, and date columns to
   verify numeric/date ordering. Empty values appear last in both directions.
4. With more than 25 monitors or 50 incidents, verify sorting applies to
   all matching records before page slicing. Changing sort starts at page 1.
   CSV export for incidents/transients retains the selected SQL sort.
5. Check all list headers: navy background, light readable labels,
   highlighted sort column, keyboard focus and sticky header while scrolling
   within a tall list. Action columns are intentionally not sortable.
6. Audit Log: sort by actor or time, then load more. New audit events do not
   shift the current snapshot; Refresh includes new entries.
7. Verify prior sound assignment, sound test, confirmed DOWN alert, and
   historical incidents are still present. Check schema:
   sqlite3 data/ncm.db "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
   Expected: 6, ok, and no foreign-key violation rows.

## Validation
- Node dependency-free UI mock tests and Python SQLite tests are included.
- All supplied and added JS tests and SQLite tests passed in the authoring
  environment. Actual Go compilation and browser rendering must be checked
  on the user's server; the authoring environment lacks a Go compiler.
- No schema or config changes. No live DB is included in the ZIP.
