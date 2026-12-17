-- migration:      20261217110000
-- description:    create kubernetes_workload_provisioning.docker_hosts per-tenant Docker host registry with optimistic version and FORCE row level security
-- author:         platform-core
-- date:           2026-12-17T11:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.docker_hosts (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    name VARCHAR(63) NOT NULL,
    endpoint_type VARCHAR(16) NOT NULL,
    endpoint_address VARCHAR(512) NOT NULL,
    credential_ref JSONB NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'REGISTERED',
    engine JSONB NULL,
    labels JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_connected_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT docker_hosts_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT docker_hosts_name_uq UNIQUE (tenant_id, name),
    CONSTRAINT docker_hosts_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT docker_hosts_id_ck CHECK (id ~ '^host_[0-9a-f]{26}$'),
    CONSTRAINT docker_hosts_name_ck CHECK (name ~ '^[a-z][a-z0-9-]{1,62}$'),
    CONSTRAINT docker_hosts_endpoint_type_ck CHECK (endpoint_type IN ('UNIX_SOCKET', 'TCP_TLS', 'SSH', 'AGENT')),
    CONSTRAINT docker_hosts_status_ck CHECK (status IN ('REGISTERED', 'CONNECTED', 'UNREACHABLE', 'DISABLED')),
    CONSTRAINT docker_hosts_version_ck CHECK (version >= 1),
    CONSTRAINT docker_hosts_credential_ck CHECK (credential_ref IS NULL OR jsonb_typeof(credential_ref) = 'object'),
    CONSTRAINT docker_hosts_labels_ck CHECK (jsonb_typeof(labels) = 'object')
);

ALTER TABLE kubernetes_workload_provisioning.docker_hosts ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.docker_hosts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS docker_hosts_tenant_isolation ON kubernetes_workload_provisioning.docker_hosts;
CREATE POLICY docker_hosts_tenant_isolation ON kubernetes_workload_provisioning.docker_hosts
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON kubernetes_workload_provisioning.docker_hosts FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON kubernetes_workload_provisioning.docker_hosts TO svc_workload_provisioning;
