SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS em_cidr_allocations_tenant_isolation ON environment_management.cidr_allocations;
DROP TABLE IF EXISTS environment_management.cidr_allocations;

ALTER TABLE environment_management.cross_env_flows
    DROP COLUMN IF EXISTS soak_until,
    DROP COLUMN IF EXISTS dry_run_started_at;

ALTER TABLE environment_management.environments
    DROP COLUMN IF EXISTS kms_keys,
    DROP COLUMN IF EXISTS subnet_cidrs;
