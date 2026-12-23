-- description:    create cloud_resources, cloud_resource_history, cloud_operations, and cluster_infrastructure_links (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS self_service_provisioning.cloud_resources (
    tenant_id            VARCHAR(128)  NOT NULL,
    id                   VARCHAR(128)  NOT NULL,
    provider             VARCHAR(16)   NOT NULL,
    connection_id        VARCHAR(128)  NOT NULL,
    region               VARCHAR(64)   NOT NULL,
    resource_type        VARCHAR(64)   NOT NULL,
    provider_resource_id VARCHAR(1024) NOT NULL,
    name                 VARCHAR(256)  NOT NULL,
    environment          VARCHAR(128)  NOT NULL DEFAULT '',
    project_id           VARCHAR(128)  NOT NULL DEFAULT '',
    workspace_id         VARCHAR(128)  NOT NULL DEFAULT '',
    status               VARCHAR(32)   NOT NULL,
    managed_by           VARCHAR(32)   NOT NULL,
    tags                 JSONB         NOT NULL DEFAULT '[]'::jsonb,
    relationships        JSONB         NOT NULL DEFAULT '[]'::jsonb,
    terraform_link       JSONB         NOT NULL DEFAULT '{"managed":false}'::jsonb,
    metadata             JSONB         NOT NULL DEFAULT '{}'::jsonb,
    provider_created_at  TIMESTAMPTZ,
    discovered_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    last_synced_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    version              BIGINT        NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, id),
    CHECK (provider IN ('AWS', 'GCP')),
    CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_ssp_cloud_resources_provider_type
    ON self_service_provisioning.cloud_resources (tenant_id, provider, resource_type, region);

CREATE TABLE IF NOT EXISTS self_service_provisioning.cloud_resource_history (
    tenant_id   VARCHAR(128) NOT NULL,
    id          VARCHAR(128) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    occurred_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    kind        VARCHAR(32)  NOT NULL,
    actor_id    VARCHAR(128) NOT NULL DEFAULT '',
    run_id      VARCHAR(128) NOT NULL DEFAULT '',
    summary     VARCHAR(512) NOT NULL,
    changes     JSONB        NOT NULL DEFAULT '[]'::jsonb,
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, resource_id)
        REFERENCES self_service_provisioning.cloud_resources (tenant_id, id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_ssp_cloud_resource_history_lookup
    ON self_service_provisioning.cloud_resource_history (tenant_id, resource_id, occurred_at DESC);

CREATE TABLE IF NOT EXISTS self_service_provisioning.cloud_operations (
    tenant_id    VARCHAR(128) NOT NULL,
    id           VARCHAR(128) NOT NULL,
    kind         VARCHAR(32)  NOT NULL,
    resource_id  VARCHAR(128) NOT NULL,
    provider     VARCHAR(16)  NOT NULL DEFAULT '',
    status       VARCHAR(32)  NOT NULL,
    requested_by VARCHAR(128) NOT NULL,
    requested_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    failure      JSONB,
    PRIMARY KEY (tenant_id, id),
    CHECK (kind IN ('RESOURCE_REFRESH', 'INSTANCE_START', 'INSTANCE_STOP', 'CLUSTER_RECONNECT'))
);

CREATE TABLE IF NOT EXISTS self_service_provisioning.cluster_infrastructure_links (
    tenant_id                 VARCHAR(128) NOT NULL,
    id                        VARCHAR(128) NOT NULL,
    infrastructure_project_id VARCHAR(128) NOT NULL,
    workspace_id              VARCHAR(128) NOT NULL DEFAULT '',
    provider                  VARCHAR(16)  NOT NULL,
    cluster_resource_id       VARCHAR(128) NOT NULL,
    cluster_name              VARCHAR(128) NOT NULL,
    connection_mode           VARCHAR(32)  NOT NULL,
    connection_status         VARCHAR(32)  NOT NULL,
    api_server_reachable      BOOLEAN      NOT NULL DEFAULT false,
    last_checked_at           TIMESTAMPTZ,
    last_connected_at         TIMESTAMPTZ,
    failure_reason            VARCHAR(512) NOT NULL DEFAULT '',
    next_retry_at             TIMESTAMPTZ,
    registered_by             VARCHAR(128) NOT NULL,
    registered_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, id),
    CHECK (provider IN ('AWS', 'GCP')),
    CHECK (connection_mode IN ('DIRECT', 'PRIVATE_PROXY', 'AGENT')),
    CHECK (connection_status IN ('PENDING', 'CONNECTED', 'DEGRADED', 'UNREACHABLE', 'CREDENTIALS_EXPIRED'))
);

ALTER TABLE self_service_provisioning.cloud_resources ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.cloud_resources FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON self_service_provisioning.cloud_resources;
CREATE POLICY tenant_isolation ON self_service_provisioning.cloud_resources
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE self_service_provisioning.cloud_resource_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.cloud_resource_history FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON self_service_provisioning.cloud_resource_history;
CREATE POLICY tenant_isolation ON self_service_provisioning.cloud_resource_history
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE self_service_provisioning.cloud_operations ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.cloud_operations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON self_service_provisioning.cloud_operations;
CREATE POLICY tenant_isolation ON self_service_provisioning.cloud_operations
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE self_service_provisioning.cluster_infrastructure_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.cluster_infrastructure_links FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON self_service_provisioning.cluster_infrastructure_links;
CREATE POLICY tenant_isolation ON self_service_provisioning.cluster_infrastructure_links
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.cloud_resources TO svc_self_service_provisioning;
GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.cloud_resource_history TO svc_self_service_provisioning;
GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.cloud_operations TO svc_self_service_provisioning;
GRANT SELECT, INSERT, UPDATE, DELETE ON self_service_provisioning.cluster_infrastructure_links TO svc_self_service_provisioning;
GRANT SELECT ON self_service_provisioning.cloud_resources TO cdc_self_service_provisioning;
GRANT SELECT ON self_service_provisioning.cloud_resource_history TO cdc_self_service_provisioning;
GRANT SELECT ON self_service_provisioning.cloud_operations TO cdc_self_service_provisioning;
GRANT SELECT ON self_service_provisioning.cluster_infrastructure_links TO cdc_self_service_provisioning;
