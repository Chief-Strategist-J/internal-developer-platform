-- migration:      20261215130000
-- description:    add deploy_run_id (soft reference to deployment_orchestrator run) and image_digest to rollback_events
-- author:         platform-core
-- date:           2026-12-15T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (nullable column and constant default; no table rewrite)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers omit both columns)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 120s
-- recipe:         COLUMN | CHECK | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '120s';

ALTER TABLE automated_rollback.rollback_events
    ADD COLUMN IF NOT EXISTS deploy_run_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS image_digest VARCHAR(128) NOT NULL DEFAULT '';

ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_deploy_run_fmt_ck;
ALTER TABLE automated_rollback.rollback_events
    ADD CONSTRAINT rb_events_deploy_run_fmt_ck CHECK (deploy_run_id IS NULL OR deploy_run_id ~ '^drun_[0-9a-f]{26}$') NOT VALID;

ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_image_digest_ck;
ALTER TABLE automated_rollback.rollback_events
    ADD CONSTRAINT rb_events_image_digest_ck CHECK (image_digest = '' OR image_digest ~ '^sha256:[0-9a-f]{64}$') NOT VALID;

CREATE INDEX IF NOT EXISTS idx_rb_events_tenant_deploy_run
    ON automated_rollback.rollback_events (tenant_id, deploy_run_id)
    WHERE deploy_run_id IS NOT NULL;
