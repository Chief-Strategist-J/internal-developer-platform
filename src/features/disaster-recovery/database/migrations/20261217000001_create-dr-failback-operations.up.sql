-- migration:      20261217000001
-- description:    create dr failback operations table with forced row level security
-- author:         platform-core
-- date:           2026-12-17T10:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE TABLE only, 3s lock_timeout
-- replica_impact: negligible
-- backfill:       none
-- compatibility:  requires the app version that persists failback operations in postgres
-- reason:         failback operations were held in process memory and lost on restart
-- entity:         disaster_recovery.dr_failback_operations
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         CHECK | NOT NULL | UNIQUE | FORCE RLS | POLICY

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS disaster_recovery.dr_failback_operations (
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    public_id TEXT NOT NULL,
    tenant_id UUID NOT NULL,
    plan_id UUID NOT NULL,
    initiator TEXT NOT NULL,
    approver TEXT NOT NULL,
    state TEXT NOT NULL,
    step_results JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT dr_failback_ops_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT dr_failback_ops_public_id_uk UNIQUE (public_id)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON disaster_recovery.dr_failback_operations TO svc_disaster_recovery;

ALTER TABLE disaster_recovery.dr_failback_operations ENABLE ROW LEVEL SECURITY;
ALTER TABLE disaster_recovery.dr_failback_operations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS dr_failback_operations_tenant_isolation ON disaster_recovery.dr_failback_operations;
CREATE POLICY dr_failback_operations_tenant_isolation ON disaster_recovery.dr_failback_operations
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid OR current_setting('app.statement_scope', true) = 'platform');
