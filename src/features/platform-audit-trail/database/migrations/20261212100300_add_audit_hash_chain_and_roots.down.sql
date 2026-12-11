SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS platform_audit_trail.audit_chain_roots;
DROP FUNCTION IF EXISTS platform_audit_trail.audit_chain_roots_reject_mutation();

DROP INDEX IF EXISTS platform_audit_trail.audit_events_tenant_chain_seq_uq;
ALTER TABLE platform_audit_trail.audit_events
    DROP COLUMN IF EXISTS chain_nonce,
    DROP COLUMN IF EXISTS event_hash,
    DROP COLUMN IF EXISTS prev_hash,
    DROP COLUMN IF EXISTS chain_seq;
