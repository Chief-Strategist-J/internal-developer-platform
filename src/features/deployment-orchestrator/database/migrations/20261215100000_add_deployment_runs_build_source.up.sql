-- migration:      20261215100000
-- description:    add build source columns (dockerfile_path, build_mode, repository and commit) to deployment_runs
-- author:         platform-core
-- date:           2026-12-15T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (additive columns with constant defaults; no table rewrite)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers rely on defaults)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.deployment_runs
    ADD COLUMN IF NOT EXISTS dockerfile_path VARCHAR(512) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_mode VARCHAR(16) NOT NULL DEFAULT 'local',
    ADD COLUMN IF NOT EXISTS repository_id VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS repository_owner VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS repository_name VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ref VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS commit_sha VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS context_dir VARCHAR(512) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS repository_url VARCHAR(512) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS commit_message VARCHAR(256) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS commit_author VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_duration_ms BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS triggered_by VARCHAR(128) NOT NULL DEFAULT '';

ALTER TABLE deployment_orchestrator.deployment_runs
    DROP CONSTRAINT IF EXISTS do_runs_build_duration_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_build_duration_ck CHECK (build_duration_ms >= 0) NOT VALID;

ALTER TABLE deployment_orchestrator.deployment_runs
    DROP CONSTRAINT IF EXISTS do_runs_build_mode_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_build_mode_ck CHECK (build_mode IN ('local', 'ci')) NOT VALID;
