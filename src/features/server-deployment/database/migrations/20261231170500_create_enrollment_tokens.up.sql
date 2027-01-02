-- migration:      20261231170500
-- description:    create single use agent enrollment tokens
-- author:         platform-core
-- date:           2026-12-31T17:05:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.enrollment_tokens (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT enrollment_tokens_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT enrollment_tokens_token_hash_uk UNIQUE (tenant_id, token_hash),
    CONSTRAINT enrollment_tokens_server_id_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE server_deployment.enrollment_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.enrollment_tokens FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS enrollment_tokens_tenant_isolation ON server_deployment.enrollment_tokens;
CREATE POLICY enrollment_tokens_tenant_isolation ON server_deployment.enrollment_tokens
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.enrollment_tokens FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON server_deployment.enrollment_tokens TO svc_server_deployment;
