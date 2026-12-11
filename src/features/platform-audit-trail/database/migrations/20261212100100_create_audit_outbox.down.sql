-- migration:      20261212100100
-- description:    drop audit_outbox
-- author:         platform-core
-- date:           2026-12-12T10:01:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP FUNCTION IF EXISTS platform_audit_trail.audit_outbox_prune(INTERVAL);
DROP FUNCTION IF EXISTS platform_audit_trail.audit_outbox_guard_delete();
DROP TABLE IF EXISTS platform_audit_trail.audit_outbox;
DROP FUNCTION IF EXISTS platform_audit_trail.audit_outbox_guard_update();
