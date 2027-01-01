-- migration:      20270101240000
-- description:    create kubernetes_workload_provisioning.capacity_limits person-entered per-node CPU limits with optimistic version and FORCE row level security
-- author:         platform-core
-- date:           2027-01-01T12:00:00Z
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

CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.capacity_limits (
    tenant_id VARCHAR(128) NOT NULL,
    cluster_id VARCHAR(63) NOT NULL,
    node_name VARCHAR(253) NOT NULL,
    cpu_millis BIGINT NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT capacity_limits_pkey PRIMARY KEY (tenant_id, cluster_id, node_name),
    CONSTRAINT capacity_limits_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT capacity_limits_cpu_ck CHECK (cpu_millis >= 1),
    CONSTRAINT capacity_limits_version_ck CHECK (version >= 1)
);

ALTER TABLE kubernetes_workload_provisioning.capacity_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.capacity_limits FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS capacity_limits_tenant_isolation ON kubernetes_workload_provisioning.capacity_limits;
CREATE POLICY capacity_limits_tenant_isolation ON kubernetes_workload_provisioning.capacity_limits
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON kubernetes_workload_provisioning.capacity_limits FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON kubernetes_workload_provisioning.capacity_limits TO svc_workload_provisioning;
