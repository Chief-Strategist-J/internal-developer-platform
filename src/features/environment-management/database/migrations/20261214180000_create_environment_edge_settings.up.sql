-- Cloud DNS and IAP names used to tear down preview environments, one row per tenant.
SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS environment_management.edge_settings (
    tenant_ref          text        PRIMARY KEY CHECK (btrim(tenant_ref) <> ''),
    dns_project_id      text        NOT NULL DEFAULT '',
    dns_zone            text        NOT NULL DEFAULT '',
    iap_backend_service text        NOT NULL DEFAULT '',
    updated_by          text        NOT NULL,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

SELECT idp_shared.apply_tenant_isolation('environment_management.edge_settings', ARRAY['svc_environment_management']::name[], 'tenant_ref', false);

GRANT SELECT, INSERT, UPDATE ON environment_management.edge_settings TO svc_environment_management;
