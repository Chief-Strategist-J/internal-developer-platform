-- migration:      20261215110000
-- description:    add platform build columns (compose, build target, provider, ci run, build timestamps, claim lease, request snapshot) and widen build_mode and digest checks
-- author:         platform-core
-- date:           2026-12-15T11:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (additive columns with constant defaults; NOT VALID checks; plain index on a small partial predicate)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers rely on defaults and still write local runs)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 120s
-- recipe:         COLUMN | CHECK | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '120s';

ALTER TABLE deployment_orchestrator.deployment_runs
    ADD COLUMN IF NOT EXISTS compose_file VARCHAR(512) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS compose_service VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_target VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_provider VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ci_run_id VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ci_run_url VARCHAR(512) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS build_finished_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS build_claimed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS build_request_json TEXT NOT NULL DEFAULT '';

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_mode_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_build_mode_ck CHECK (build_mode IN ('local', 'server', 'ci')) NOT VALID;

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_digest_sha256_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_digest_sha256_ck CHECK (image_digest = '' OR image_digest ~ '^sha256:[0-9a-f]{64}$') NOT VALID;

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_provider_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_build_provider_ck CHECK (build_provider IN ('', 'docker', 'github-actions')) NOT VALID;

CREATE INDEX IF NOT EXISTS idx_do_runs_build_queue
    ON deployment_orchestrator.deployment_runs (created_at)
    WHERE status = 'PENDING' AND image_digest = '';
