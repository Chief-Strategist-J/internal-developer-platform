SELECT col AS missing_object
FROM unnest(ARRAY['app_public_id','environment','namespace','cluster_public_id']) AS col
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'deployment_strategies' AND table_name = 'rollout_executions' AND column_name = col
);
