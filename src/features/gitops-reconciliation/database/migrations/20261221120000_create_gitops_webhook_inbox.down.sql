SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE gitops_reconciliation.gitops_outbox_events
    DROP CONSTRAINT IF EXISTS gitops_outbox_events_event_type_ck;

ALTER TABLE gitops_reconciliation.gitops_outbox_events
    ADD CONSTRAINT gitops_outbox_events_event_type_ck
    CHECK (event_type IN ('ReconciliationSucceeded', 'ReconciliationFailed', 'RollbackTriggered'));

DROP TABLE IF EXISTS gitops_reconciliation.webhook_inbox;
