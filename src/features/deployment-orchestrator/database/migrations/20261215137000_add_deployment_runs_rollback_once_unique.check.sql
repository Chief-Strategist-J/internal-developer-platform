SELECT 'do_runs_rollback_once_uq' AS missing_object
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_indexes
    WHERE schemaname = 'deployment_orchestrator'
      AND tablename = 'deployment_runs'
      AND indexname = 'do_runs_rollback_once_uq'
);
