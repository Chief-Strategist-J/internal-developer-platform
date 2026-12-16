-- migration:      20261215100000
-- description:    drop the 13 build source columns (dockerfile_path, build_mode, repository_id/owner/name, ref, commit_sha, context_dir, repository_url, commit_message, commit_author, build_duration_ms, triggered_by) from deployment_runs
-- author:         platform-core
-- date:           2026-12-15T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_duration_ck;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_build_mode_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    DROP COLUMN IF EXISTS triggered_by,
    DROP COLUMN IF EXISTS build_duration_ms,
    DROP COLUMN IF EXISTS commit_author,
    DROP COLUMN IF EXISTS commit_message,
    DROP COLUMN IF EXISTS repository_url,
    DROP COLUMN IF EXISTS context_dir,
    DROP COLUMN IF EXISTS commit_sha,
    DROP COLUMN IF EXISTS ref,
    DROP COLUMN IF EXISTS repository_name,
    DROP COLUMN IF EXISTS repository_owner,
    DROP COLUMN IF EXISTS repository_id,
    DROP COLUMN IF EXISTS build_mode,
    DROP COLUMN IF EXISTS dockerfile_path;
