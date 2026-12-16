-- migration:      20261216100000
-- description:    create kubernetes_workload_provisioning.cluster_metadata for operator-editable cluster metadata keyed by owning project with optimistic version
-- author:         platform-core
-- date:           2026-12-16T10:00:00Z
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

CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.cluster_metadata (
    owner_id VARCHAR(128) NOT NULL,
    cluster_id VARCHAR(63) NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    environment TEXT NOT NULL DEFAULT '',
    labels JSONB NOT NULL DEFAULT '{}'::jsonb,
    annotations JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL,
    deleted BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT cluster_metadata_pkey PRIMARY KEY (owner_id, cluster_id),
    CONSTRAINT cluster_metadata_owner_ck CHECK (owner_id <> '' AND owner_id = btrim(owner_id)),
    CONSTRAINT cluster_metadata_cluster_ck CHECK (cluster_id <> ''),
    CONSTRAINT cluster_metadata_version_ck CHECK (version >= 1),
    CONSTRAINT cluster_metadata_labels_ck CHECK (jsonb_typeof(labels) = 'object'),
    CONSTRAINT cluster_metadata_annotations_ck CHECK (jsonb_typeof(annotations) = 'object')
);

ALTER TABLE kubernetes_workload_provisioning.cluster_metadata ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.cluster_metadata FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata;
DROP POLICY IF EXISTS cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata;
DROP POLICY IF EXISTS cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata;
DROP POLICY IF EXISTS cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata FOR SELECT
    USING (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR owner_id = '~' OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata FOR INSERT
    WITH CHECK (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata FOR UPDATE
    USING (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR current_setting('app.statement_scope', true) = 'platform');
CREATE POLICY cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata FOR DELETE
    USING (current_setting('app.statement_scope', true) = 'platform');

REVOKE ALL ON kubernetes_workload_provisioning.cluster_metadata FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON kubernetes_workload_provisioning.cluster_metadata TO svc_workload_provisioning;
