-- migration:      20261216110000
-- description:    create kubernetes_workload_provisioning.cluster_outbox_events transactional outbox for cluster domain events
-- author:         platform-core
-- date:           2026-12-16T11:00:00Z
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

CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.cluster_outbox_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id VARCHAR(255) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL,
    CONSTRAINT cluster_outbox_events_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT cluster_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT cluster_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT cluster_outbox_type_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT cluster_outbox_payload_ck CHECK (jsonb_typeof(payload_json) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_cluster_outbox_events_unpublished
    ON kubernetes_workload_provisioning.cluster_outbox_events (occurred_at, id) WHERE published_at IS NULL;

ALTER TABLE kubernetes_workload_provisioning.cluster_outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.cluster_outbox_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS cluster_outbox_tenant_isolation ON kubernetes_workload_provisioning.cluster_outbox_events;
CREATE POLICY cluster_outbox_tenant_isolation ON kubernetes_workload_provisioning.cluster_outbox_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cdc_kubernetes_workload_provisioning') THEN
        CREATE ROLE cdc_kubernetes_workload_provisioning NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT cdc_kubernetes_workload_provisioning TO idp_app;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA kubernetes_workload_provisioning TO cdc_kubernetes_workload_provisioning;
SELECT idp_shared.apply_outbox_relay_policy('kubernetes_workload_provisioning.cluster_outbox_events', 'cdc_kubernetes_workload_provisioning');

REVOKE ALL ON kubernetes_workload_provisioning.cluster_outbox_events FROM PUBLIC;
GRANT SELECT, INSERT ON kubernetes_workload_provisioning.cluster_outbox_events TO svc_workload_provisioning;
GRANT UPDATE (published_at) ON kubernetes_workload_provisioning.cluster_outbox_events TO svc_workload_provisioning;
