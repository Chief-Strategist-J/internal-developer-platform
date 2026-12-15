SELECT col AS missing_object
FROM unnest(ARRAY['replicas']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'deployment_strategies'
      AND table_name = 'rollout_plans'
      AND column_name = col
);
