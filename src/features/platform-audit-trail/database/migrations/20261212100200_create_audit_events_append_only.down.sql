-- migration:      20261212100200
-- description:    drop audit_events
-- author:         platform-core
-- date:           2026-12-12T10:02:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS platform_audit_trail.audit_events;
