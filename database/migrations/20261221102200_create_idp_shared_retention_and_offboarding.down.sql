SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP FUNCTION IF EXISTS platform.offboard_tenant(TEXT, INT);
DROP FUNCTION IF EXISTS platform.prune_expired_records(INT);
DROP TABLE IF EXISTS platform.tenant_offboarding_events;
DROP TABLE IF EXISTS platform.retention_evidence;
DROP TABLE IF EXISTS platform.legal_holds;
