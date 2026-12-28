SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE infrastructure_as_code.cloud_connections DROP CONSTRAINT IF EXISTS iac_conn_provider_ck;
ALTER TABLE infrastructure_as_code.cloud_connections
    ADD CONSTRAINT iac_conn_provider_ck CHECK (provider IN ('AWS', 'GCP'));

ALTER TABLE infrastructure_as_code.cloud_connections
    DROP CONSTRAINT IF EXISTS iac_conn_azure_fields_ck,
    DROP CONSTRAINT IF EXISTS iac_conn_http_fields_ck,
    DROP CONSTRAINT IF EXISTS iac_conn_approval_ck,
    DROP COLUMN IF EXISTS azure_tenant_id,
    DROP COLUMN IF EXISTS azure_client_id,
    DROP COLUMN IF EXISTS azure_subscription_id,
    DROP COLUMN IF EXISTS base_url,
    DROP COLUMN IF EXISTS health_path,
    DROP COLUMN IF EXISTS allowed_private_cidr,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS changed_by,
    DROP COLUMN IF EXISTS approved_by,
    DROP COLUMN IF EXISTS approved_at;
