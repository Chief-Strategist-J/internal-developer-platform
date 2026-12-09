-- migration:      20261209151000
-- description:    forward-only additive columns are kept (data-preserving); only the checks and index are removed

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP INDEX IF EXISTS automated_rollback.idx_rb_outbox_unpublished;
ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_outcome_ck;
ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_page_outcome_ck;
