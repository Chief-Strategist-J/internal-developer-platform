SELECT col AS missing_object
FROM unnest(ARRAY['compose_file', 'compose_service', 'build_target', 'build_provider', 'ci_run_id', 'ci_run_url', 'build_started_at', 'build_finished_at', 'build_claimed_at', 'build_request_json']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'deployment_orchestrator'
      AND table_name = 'deployment_runs'
      AND column_name = col
)
UNION ALL
SELECT c AS missing_object
FROM unnest(ARRAY['do_runs_build_mode_ck', 'do_runs_digest_sha256_ck', 'do_runs_build_provider_ck']) AS c
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE pg_constraint.conname = c
);
