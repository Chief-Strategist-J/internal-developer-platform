-- migration:      20261215130000
-- description:    drop deploy_run_id and image_digest from rollback_events
-- author:         platform-core
-- date:           2026-12-15T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS automated_rollback.idx_rb_events_tenant_deploy_run;
ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_image_digest_ck;
ALTER TABLE automated_rollback.rollback_events DROP CONSTRAINT IF EXISTS rb_events_deploy_run_fmt_ck;
ALTER TABLE automated_rollback.rollback_events
    DROP COLUMN IF EXISTS image_digest,
    DROP COLUMN IF EXISTS deploy_run_id;
