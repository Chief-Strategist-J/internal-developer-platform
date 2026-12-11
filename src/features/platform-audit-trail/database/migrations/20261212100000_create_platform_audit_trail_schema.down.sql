-- migration:      20261212100000
-- description:    drop platform_audit_trail schema and guard function
-- author:         platform-core
-- date:           2026-12-12T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP FUNCTION IF EXISTS platform_audit_trail.audit_reject_mutation();
DROP SCHEMA IF EXISTS platform_audit_trail;
