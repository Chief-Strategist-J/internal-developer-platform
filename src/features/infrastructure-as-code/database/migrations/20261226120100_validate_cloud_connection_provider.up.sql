SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE infrastructure_as_code.cloud_connections VALIDATE CONSTRAINT iac_conn_provider_ck;
ALTER TABLE infrastructure_as_code.cloud_connections VALIDATE CONSTRAINT iac_conn_azure_fields_ck;
ALTER TABLE infrastructure_as_code.cloud_connections VALIDATE CONSTRAINT iac_conn_http_fields_ck;
ALTER TABLE infrastructure_as_code.cloud_connections VALIDATE CONSTRAINT iac_conn_approval_ck;
