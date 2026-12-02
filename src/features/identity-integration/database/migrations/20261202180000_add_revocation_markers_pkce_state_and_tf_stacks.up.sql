-- migration:      20261202180000
-- description:    add pre-session revocation markers, PKCE state store, and CI Terraform stack columns
-- author:         platform-security
-- date:           2026-12-02T18:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         EC-I13 pre-session logout markers, CSRF state/nonce persistence, ID-01/ID-10 Terraform HCL
-- entity:         identity_integration
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | COLUMN | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS identity_integration.identity_revocation_markers (
    tenant_id   VARCHAR(128) NOT NULL,
    marker_key  VARCHAR(512) NOT NULL CHECK (marker_key <> ''),
    issuer      VARCHAR(512) NOT NULL DEFAULT '',
    subject     VARCHAR(255) NOT NULL DEFAULT '',
    session_id  VARCHAR(128) NOT NULL DEFAULT '',
    reason      TEXT         NOT NULL DEFAULT '',
    issued_at   TIMESTAMPTZ  NOT NULL,
    expires_at  TIMESTAMPTZ  NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT identity_revocation_markers_pk PRIMARY KEY (tenant_id, marker_key),
    CONSTRAINT is_revmk_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_revocation_markers ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_revocation_markers FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_revmk_tenant ON identity_integration.identity_revocation_markers;
CREATE POLICY p_id_revmk_tenant ON identity_integration.identity_revocation_markers USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_oidc_states (
    tenant_id     VARCHAR(128) NOT NULL,
    state_token   VARCHAR(255) NOT NULL CHECK (state_token <> ''),
    issuer_url    VARCHAR(512) NOT NULL,
    nonce         VARCHAR(255) NOT NULL,
    redirect_uri  VARCHAR(512) NOT NULL DEFAULT '',
    consumed      BOOLEAN      NOT NULL DEFAULT FALSE,
    expires_at    TIMESTAMPTZ  NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT identity_oidc_states_pk PRIMARY KEY (tenant_id, state_token),
    CONSTRAINT is_ost_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_oidc_states ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_oidc_states FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_ost_tenant ON identity_integration.identity_oidc_states;
CREATE POLICY p_id_ost_tenant ON identity_integration.identity_oidc_states USING (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE identity_integration.identity_ci_trusts
    ADD COLUMN IF NOT EXISTS resolved_repo_id VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS terraform_stack_hcl TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pr_ref VARCHAR(255) NOT NULL DEFAULT '';

GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA identity_integration TO svc_identity_integration;
