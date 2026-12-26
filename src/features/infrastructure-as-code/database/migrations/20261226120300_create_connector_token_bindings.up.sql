SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS infrastructure_as_code.connector_token_bindings (
    tenant_id VARCHAR(128) NOT NULL,
    credential_ref VARCHAR(512) NOT NULL,
    origin VARCHAR(512) NOT NULL,
    PRIMARY KEY (tenant_id, credential_ref)
);

ALTER TABLE infrastructure_as_code.connector_token_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.connector_token_bindings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS connector_token_bindings_tenant_isolation ON infrastructure_as_code.connector_token_bindings;
CREATE POLICY connector_token_bindings_tenant_isolation ON infrastructure_as_code.connector_token_bindings
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR tenant_id = NULLIF(current_setting('app.current_tenant', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR tenant_id = NULLIF(current_setting('app.current_tenant', true), ''));

REVOKE ALL ON infrastructure_as_code.connector_token_bindings FROM PUBLIC;
GRANT SELECT, INSERT ON infrastructure_as_code.connector_token_bindings TO svc_infrastructure_as_code;
