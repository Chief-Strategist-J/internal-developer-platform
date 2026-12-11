-- migration:      20261212110300
-- description:    create secret_bindings authorizing workload subjects per secret with RLS
-- author:         platform-core
-- date:           2026-12-12T11:03:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.secret_bindings (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    secret_id VARCHAR(128) NOT NULL,
    subject_kind VARCHAR(32) NOT NULL,
    subject_ref VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT secret_bindings_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT secret_bindings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT secret_bindings_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT secret_bindings_subject_kind_ck CHECK (subject_kind IN ('k8s_service_account')),
    CONSTRAINT secret_bindings_subject_ref_ck CHECK (subject_ref <> '' AND subject_ref = btrim(subject_ref)),
    CONSTRAINT secret_bindings_subject_uk UNIQUE (tenant_id, secret_id, subject_kind, subject_ref),
    CONSTRAINT secret_bindings_secret_fk FOREIGN KEY (tenant_id, secret_id) REFERENCES secrets_management.secrets (tenant_id, id)
);

ALTER TABLE secrets_management.secret_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.secret_bindings FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS secret_bindings_select_isolation ON secrets_management.secret_bindings;
CREATE POLICY secret_bindings_select_isolation ON secrets_management.secret_bindings
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secret_bindings_insert_isolation ON secrets_management.secret_bindings;
CREATE POLICY secret_bindings_insert_isolation ON secrets_management.secret_bindings
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON secrets_management.secret_bindings FROM PUBLIC;
GRANT SELECT, INSERT ON secrets_management.secret_bindings TO svc_secrets_management;
