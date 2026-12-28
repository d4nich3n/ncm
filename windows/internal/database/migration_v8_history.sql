-- The history snapshot keeps groups as they were at event creation.
ALTER TABLE incidents ADD COLUMN monitor_groups_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE transient_failures ADD COLUMN monitor_groups_json TEXT NOT NULL DEFAULT '[]';
DROP VIEW connectivity_events;
CREATE VIEW connectivity_events AS
 SELECT id,'incident' AS kind,monitor_id,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port,started_at_ms,recovered_at_ms,closed_at_ms,closure_reason,reason,acknowledged_at_ms,acknowledged_by,0 AS failures,monitor_groups_json FROM incidents
 UNION ALL
 SELECT id,'transient',monitor_id,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port,started_at_ms,recovered_at_ms,NULL,'',reason,NULL,'',failures,monitor_groups_json FROM transient_failures;
