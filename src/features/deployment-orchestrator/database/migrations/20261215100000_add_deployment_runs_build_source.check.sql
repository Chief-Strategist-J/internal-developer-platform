SELECT col AS missing_object
FROM unnest(ARRAY['dockerfile_path', 'build_mode', 'repository_id', 'repository_owner', 'repository_name', 'ref', 'commit_sha', 'context_dir', 'repository_url', 'commit_message', 'commit_author', 'build_duration_ms', 'triggered_by']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'deployment_orchestrator'
      AND table_name = 'deployment_runs'
      AND column_name = col
);
