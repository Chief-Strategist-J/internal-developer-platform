SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS gitops_reconciliation.webhook_inbox (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    delivery_key VARCHAR(128) NOT NULL,
    repository_url TEXT NOT NULL DEFAULT '',
    branch VARCHAR(255) NOT NULL DEFAULT '',
    commit_sha VARCHAR(128) NOT NULL DEFAULT '',
    body BYTEA NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    processed_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT gitops_webhook_inbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT gitops_webhook_inbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT gitops_webhook_inbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT gitops_webhook_inbox_delivery_ck CHECK (delivery_key <> '' AND delivery_key = btrim(delivery_key)),
    CONSTRAINT gitops_webhook_inbox_attempts_ck CHECK (attempts >= 0),
    CONSTRAINT gitops_webhook_inbox_expiry_ck CHECK (expires_at > received_at)
);

CREATE INDEX IF NOT EXISTS idx_gitops_webhook_inbox_pending
    ON gitops_reconciliation.webhook_inbox (received_at)
    WHERE processed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_gitops_webhook_inbox_expires
    ON gitops_reconciliation.webhook_inbox (expires_at);

ALTER TABLE gitops_reconciliation.webhook_inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE gitops_reconciliation.webhook_inbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS gitops_webhook_inbox_tenant_isolation ON gitops_reconciliation.webhook_inbox;
CREATE POLICY gitops_webhook_inbox_tenant_isolation ON gitops_reconciliation.webhook_inbox
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    );

REVOKE ALL ON gitops_reconciliation.webhook_inbox FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON gitops_reconciliation.webhook_inbox TO svc_gitops_reconciliation, svc_platform_worker;

DO $$
DECLARE
    c TEXT;
BEGIN
    FOR c IN
        SELECT conname
        FROM pg_constraint
        WHERE conrelid = 'gitops_reconciliation.gitops_outbox_events'::regclass
          AND contype = 'c'
          AND pg_get_constraintdef(oid) LIKE '%event_type%'
    LOOP
        EXECUTE format('ALTER TABLE gitops_reconciliation.gitops_outbox_events DROP CONSTRAINT %I', c);
    END LOOP;
END $$;

ALTER TABLE gitops_reconciliation.gitops_outbox_events
    ADD CONSTRAINT gitops_outbox_events_event_type_ck
    CHECK (event_type IN ('ReconciliationSucceeded', 'ReconciliationFailed', 'RollbackTriggered', 'WebhookReceived'));
