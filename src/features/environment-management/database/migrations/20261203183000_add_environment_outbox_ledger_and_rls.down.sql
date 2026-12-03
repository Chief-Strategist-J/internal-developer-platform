SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS environment_management.processed_events;
DROP TABLE IF EXISTS environment_management.outbox;
DROP TABLE IF EXISTS environment_management.operation_ledger;

ALTER TABLE environment_management.access_requests
    DROP COLUMN IF EXISTS ticket_ref,
    DROP COLUMN IF EXISTS tenant_ref;

ALTER TABLE environment_management.promotions
    DROP COLUMN IF EXISTS pr_url,
    DROP COLUMN IF EXISTS break_glass_approvers,
    DROP COLUMN IF EXISTS incident_link,
    DROP COLUMN IF EXISTS emergency,
    DROP COLUMN IF EXISTS app_ref,
    DROP COLUMN IF EXISTS tenant_ref;

ALTER TABLE environment_management.cross_env_flows
    DROP COLUMN IF EXISTS rendered_controls,
    DROP COLUMN IF EXISTS tenant_ref;

ALTER TABLE environment_management.ephemeral_previews
    DROP COLUMN IF EXISTS dns_record,
    DROP COLUMN IF EXISTS namespace;

ALTER TABLE environment_management.environments
    DROP COLUMN IF EXISTS terraform_stack,
    DROP COLUMN IF EXISTS retention_decision,
    DROP COLUMN IF EXISTS posture_status,
    DROP COLUMN IF EXISTS data_classes,
    DROP COLUMN IF EXISTS project_numbers;

ALTER TABLE environment_management.env_types
    DROP COLUMN IF EXISTS allow_emergency,
    DROP COLUMN IF EXISTS required_apis;

ALTER TABLE environment_management.env_classes
    DROP COLUMN IF EXISTS max_quota_per_tenant;
