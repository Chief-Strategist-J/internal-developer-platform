SELECT col AS missing_object
FROM unnest(ARRAY['strategy_id', 'rolled_back_from_run_id', 'rollback_reason']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'deployment_orchestrator'
      AND table_name = 'deployment_runs'
      AND column_name = col
);
