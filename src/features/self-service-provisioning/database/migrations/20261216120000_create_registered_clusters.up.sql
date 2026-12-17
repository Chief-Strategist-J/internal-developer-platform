-- migration:      20261216120000
-- description:    create self_service_provisioning.registered_clusters durable cluster registry and relay grant on outbox
-- author:         platform-core
-- date:           2026-12-16T12:00:00Z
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

CREATE TABLE IF NOT EXISTS self_service_provisioning.registered_clusters (
    cluster_id VARCHAR(63) PRIMARY KEY CHECK (cluster_id <> ''),
    project_id VARCHAR(128) NOT NULL CHECK (project_id <> '' AND project_id = btrim(project_id)),
    spec_json JSONB NOT NULL CHECK (jsonb_typeof(spec_json) = 'object'),
    status VARCHAR(32) NOT NULL CHECK (status IN ('PROVISIONING', 'READY', 'DEGRADED', 'NON_COMPLIANT', 'FAILED')),
    posture_json JSONB NOT NULL CHECK (jsonb_typeof(posture_json) = 'object'),
    version BIGINT NOT NULL DEFAULT 1 CHECK (version >= 1),
    unregistered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ssp_registered_clusters_project
    ON self_service_provisioning.registered_clusters (project_id, created_at) WHERE unregistered_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_ssp_outbox_unpublished
    ON self_service_provisioning.outbox (occurred_at, id) WHERE published_at IS NULL;

DO $$
DECLARE
    v_role text;
BEGIN
    FOREACH v_role IN ARRAY ARRAY['svc_self_service_provisioning', 'cdc_self_service_provisioning'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = v_role) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS', v_role);
        END IF;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
            EXECUTE format('GRANT %I TO idp_app', v_role);
        END IF;
    END LOOP;
END
$$;

GRANT USAGE ON SCHEMA self_service_provisioning TO svc_self_service_provisioning, cdc_self_service_provisioning;

ALTER TABLE self_service_provisioning.outbox ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128);
UPDATE self_service_provisioning.outbox SET tenant_id = COALESCE(NULLIF(payload->>'tenantId', ''), 'unknown') WHERE tenant_id IS NULL;
ALTER TABLE self_service_provisioning.outbox ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE self_service_provisioning.outbox DROP CONSTRAINT IF EXISTS ssp_outbox_tenant_ck;
ALTER TABLE self_service_provisioning.outbox ADD CONSTRAINT ssp_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id));

ALTER TABLE self_service_provisioning.registered_clusters ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.registered_clusters FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS registered_clusters_select ON self_service_provisioning.registered_clusters;
DROP POLICY IF EXISTS registered_clusters_insert ON self_service_provisioning.registered_clusters;
DROP POLICY IF EXISTS registered_clusters_update ON self_service_provisioning.registered_clusters;
DROP POLICY IF EXISTS registered_clusters_delete ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_select ON self_service_provisioning.registered_clusters FOR SELECT
    USING (project_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY registered_clusters_insert ON self_service_provisioning.registered_clusters FOR INSERT
    WITH CHECK (project_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY registered_clusters_update ON self_service_provisioning.registered_clusters FOR UPDATE
    USING (project_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (project_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY registered_clusters_delete ON self_service_provisioning.registered_clusters FOR DELETE
    USING (current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE self_service_provisioning.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS ssp_outbox_tenant_isolation ON self_service_provisioning.outbox;
CREATE POLICY ssp_outbox_tenant_isolation ON self_service_provisioning.outbox
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
SELECT idp_shared.apply_outbox_relay_policy('self_service_provisioning.outbox', 'cdc_self_service_provisioning');

REVOKE ALL ON self_service_provisioning.registered_clusters FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON self_service_provisioning.registered_clusters TO svc_self_service_provisioning;
GRANT SELECT, INSERT ON self_service_provisioning.outbox TO svc_self_service_provisioning;
GRANT UPDATE (published_at) ON self_service_provisioning.outbox TO svc_self_service_provisioning;
