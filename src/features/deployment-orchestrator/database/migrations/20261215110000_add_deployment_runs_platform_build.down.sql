-- migration:      20261215110000
-- description:    drop platform build columns and restore the previous build_mode and digest checks
-- author:         platform-core
-- date:           2026-12-15T11:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS deployment_orchestrator.idx_do_runs_build_queue;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_provider_ck;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_digest_sha256_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$') NOT VALID;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_mode_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_build_mode_ck CHECK (build_mode IN ('local', 'ci')) NOT VALID;
ALTER TABLE deployment_orchestrator.deployment_runs
    DROP COLUMN IF EXISTS build_request_json,
    DROP COLUMN IF EXISTS build_claimed_at,
    DROP COLUMN IF EXISTS build_finished_at,
    DROP COLUMN IF EXISTS build_started_at,
    DROP COLUMN IF EXISTS ci_run_url,
    DROP COLUMN IF EXISTS ci_run_id,
    DROP COLUMN IF EXISTS build_provider,
    DROP COLUMN IF EXISTS build_target,
    DROP COLUMN IF EXISTS compose_service,
    DROP COLUMN IF EXISTS compose_file;
