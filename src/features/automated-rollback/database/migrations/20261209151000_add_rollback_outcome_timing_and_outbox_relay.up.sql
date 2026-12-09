-- migration:      20261209151000
-- description:    persist page_outcome, false_positive outcome, distinct stable/git-sync timestamps, and outbox relay bookkeeping (forward-only additive)
-- author:         platform-core
-- date:           2026-12-09T15:10:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    ADD COLUMN with constant defaults (metadata-only on PostgreSQL 11+); constraints added NOT VALID then validated
-- replica_impact: negligible
-- backfill:       none; existing rows default to empty outcome and NULL timestamps
-- compatibility:  backward and forward compatible with app versions N and N-1 (additive columns)
-- reason:         RB-04 page outcome replay, RB-14 detect-to-stable vs git-sync durations, false-rollback rate, and outbox relay with poison parking
-- entity:         automated_rollback.rollback_events, automated_rollback.outbox
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         ADD COLUMN | NOT VALID CHECK | VALIDATE | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE automated_rollback.rollback_events
    ADD COLUMN IF NOT EXISTS page_outcome VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS outcome VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS stable_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS git_synced_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS outcome_at TIMESTAMPTZ;

ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_page_outcome_ck;
ALTER TABLE automated_rollback.rollback_events
    ADD CONSTRAINT rb_events_page_outcome_ck CHECK (page_outcome IN ('', 'PAGE_ON_CALL')) NOT VALID;
ALTER TABLE automated_rollback.rollback_events VALIDATE CONSTRAINT rb_events_page_outcome_ck;

ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_outcome_ck;
ALTER TABLE automated_rollback.rollback_events
    ADD CONSTRAINT rb_events_outcome_ck CHECK (outcome IN ('', 'false_positive')) NOT VALID;
ALTER TABLE automated_rollback.rollback_events VALIDATE CONSTRAINT rb_events_outcome_ck;

ALTER TABLE automated_rollback.outbox
    ADD COLUMN IF NOT EXISTS attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS parked_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_error VARCHAR(64) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_rb_outbox_unpublished
    ON automated_rollback.outbox (occurred_at, id)
    WHERE published_at IS NULL AND parked_at IS NULL;
