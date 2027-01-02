SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS gitops_reconciliation.webhook_secrets (
    tenant_id VARCHAR(128) NOT NULL,
    secret_ref VARCHAR(255) NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT gitops_webhook_secrets_pk PRIMARY KEY (tenant_id),
    CONSTRAINT gitops_webhook_secrets_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT gitops_webhook_secrets_version_ck CHECK (version >= 1)
);

ALTER TABLE gitops_reconciliation.webhook_secrets ENABLE ROW LEVEL SECURITY;
ALTER TABLE gitops_reconciliation.webhook_secrets FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS gitops_webhook_secrets_tenant_isolation ON gitops_reconciliation.webhook_secrets;
CREATE POLICY gitops_webhook_secrets_tenant_isolation ON gitops_reconciliation.webhook_secrets
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON gitops_reconciliation.webhook_secrets FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON gitops_reconciliation.webhook_secrets TO svc_gitops_reconciliation;
GRANT SELECT ON gitops_reconciliation.webhook_secrets TO svc_platform_worker;
