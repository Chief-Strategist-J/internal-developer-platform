-- migration:      20261207164500
-- description:    add IPAM cidr_allocations table, environment subnet/kms metadata, and cross_env_flows soak timestamps
-- author:         platform-core
-- date:           2026-12-07T16:45:00Z
-- reversible:     YES
-- lock_impact:    LOW (metadata-only ADD COLUMN with defaults/nulls + CREATE TABLE IF NOT EXISTS)
-- replica_impact: NONE (additive DDL, no table rewrite)
-- compatibility:  BACKWARD_COMPATIBLE (existing readers ignore nullable/defaulted columns)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         ALTER | TABLE | INDEX | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE environment_management.environments
    ADD COLUMN IF NOT EXISTS subnet_cidrs JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS kms_keys JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE environment_management.cross_env_flows
    ADD COLUMN IF NOT EXISTS dry_run_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS soak_until TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS environment_management.cidr_allocations (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    env_class_id VARCHAR(128) NOT NULL,
    region VARCHAR(64) NOT NULL,
    env_uid VARCHAR(128) NOT NULL,
    cidr VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_cidr_allocations_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT em_cidr_class_region_uq UNIQUE (env_class_id, region, cidr),
    CONSTRAINT em_cidr_env_fk FOREIGN KEY (env_uid) REFERENCES environment_management.environments(env_uid) ON DELETE RESTRICT,
    CONSTRAINT em_cidr_non_empty_ck CHECK (trim(tenant_id) <> '' AND trim(cidr) <> '')
);

CREATE INDEX IF NOT EXISTS idx_em_cidr_class_region
    ON environment_management.cidr_allocations (env_class_id, region);

ALTER TABLE environment_management.cidr_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.cidr_allocations FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS em_cidr_allocations_tenant_isolation ON environment_management.cidr_allocations;
CREATE POLICY em_cidr_allocations_tenant_isolation
    ON environment_management.cidr_allocations
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_environment_management') THEN
        EXECUTE 'GRANT SELECT, INSERT, UPDATE ON TABLE environment_management.cidr_allocations TO svc_environment_management';
    END IF;
END
$$;
