SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE infrastructure_as_code.cloud_connections
    ADD COLUMN IF NOT EXISTS azure_tenant_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS azure_client_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS azure_subscription_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS base_url VARCHAR(512),
    ADD COLUMN IF NOT EXISTS health_path VARCHAR(512),
    ADD COLUMN IF NOT EXISTS allowed_private_cidr CIDR,
    ADD COLUMN IF NOT EXISTS created_by VARCHAR(256),
    ADD COLUMN IF NOT EXISTS changed_by VARCHAR(256),
    ADD COLUMN IF NOT EXISTS approved_by VARCHAR(256),
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ;

ALTER TABLE infrastructure_as_code.cloud_connections DROP CONSTRAINT IF EXISTS iac_conn_provider_ck;
ALTER TABLE infrastructure_as_code.cloud_connections
    ADD CONSTRAINT iac_conn_provider_ck CHECK (provider IN ('AWS', 'GCP', 'AZURE', 'HTTP')) NOT VALID;

ALTER TABLE infrastructure_as_code.cloud_connections DROP CONSTRAINT IF EXISTS iac_conn_azure_fields_ck;
ALTER TABLE infrastructure_as_code.cloud_connections
    ADD CONSTRAINT iac_conn_azure_fields_ck CHECK (
        num_nonnulls(azure_tenant_id, azure_client_id, azure_subscription_id) = CASE WHEN provider = 'AZURE' THEN 3 ELSE 0 END) NOT VALID;

ALTER TABLE infrastructure_as_code.cloud_connections DROP CONSTRAINT IF EXISTS iac_conn_http_fields_ck;
ALTER TABLE infrastructure_as_code.cloud_connections
    ADD CONSTRAINT iac_conn_http_fields_ck CHECK (
        (provider = 'HTTP' AND num_nonnulls(base_url, health_path) = 2 AND base_url LIKE 'https://%')
        OR (provider <> 'HTTP' AND num_nonnulls(base_url, health_path, allowed_private_cidr) = 0)) NOT VALID;

ALTER TABLE infrastructure_as_code.cloud_connections DROP CONSTRAINT IF EXISTS iac_conn_approval_ck;
ALTER TABLE infrastructure_as_code.cloud_connections
    ADD CONSTRAINT iac_conn_approval_ck CHECK (num_nonnulls(approved_by, approved_at) IN (0, 2)) NOT VALID;
