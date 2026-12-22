-- migration:      20261222170000
-- description:    allow TFP enforcement point on policies, create terraform_plan_checks table, and enforce FORCE RLS on policy_as_code tables
-- author:         platform-core
-- date:           2026-12-22T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ALTER_CHECK | TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE policy_as_code.policies
    DROP CONSTRAINT IF EXISTS policies_enforcement_point_ck;

ALTER TABLE policy_as_code.policies
    ADD CONSTRAINT policies_enforcement_point_ck
    CHECK (enforcement_point IN ('CEL', 'PSA', 'PC', 'BA', 'ORG', 'CI', 'ACD', 'TFP')) NOT VALID;

ALTER TABLE policy_as_code.policies
    VALIDATE CONSTRAINT policies_enforcement_point_ck;

CREATE TABLE IF NOT EXISTS policy_as_code.terraform_plan_checks (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    plan_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL,
    results_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT pac_tfp_checks_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT pac_tfp_checks_plan_ck CHECK (plan_id <> '' AND plan_id = btrim(plan_id)),
    CONSTRAINT pac_tfp_checks_status_ck CHECK (status IN ('NOT_EVALUATED', 'PASSED', 'WARNED', 'FAILED'))
);

CREATE INDEX IF NOT EXISTS idx_pac_tfp_checks_plan
    ON policy_as_code.terraform_plan_checks (tenant_id, plan_id, evaluated_at DESC);

ALTER TABLE policy_as_code.outbox
    ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128) NOT NULL DEFAULT 'default';

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['policies', 'policy_exceptions', 'policy_violations', 'terraform_plan_checks', 'outbox'] LOOP
        EXECUTE format('ALTER TABLE policy_as_code.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE policy_as_code.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON policy_as_code.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format(
            $p$CREATE POLICY %I ON policy_as_code.%I
               USING (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
                   OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
               )
               WITH CHECK (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
               )$p$,
            tbl || '_tenant_isolation', tbl
        );
        EXECUTE format('REVOKE ALL ON policy_as_code.%I FROM PUBLIC', tbl);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON policy_as_code.%I TO svc_policy_as_code', tbl);
        EXECUTE format('GRANT SELECT ON policy_as_code.%I TO svc_platform_worker', tbl);
    END LOOP;
END $$;
