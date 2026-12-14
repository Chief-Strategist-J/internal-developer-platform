-- migration:      20261214150000
-- description:    drop the processed_events inbox and its prune function
-- author:         platform-core
-- date:           2026-12-14T15:00:00Z
-- reversible:     YES

SET lock_timeout = '3s';

DROP FUNCTION IF EXISTS platform_audit_trail.processed_events_prune(INTERVAL);
DROP TABLE IF EXISTS platform_audit_trail.processed_events;
