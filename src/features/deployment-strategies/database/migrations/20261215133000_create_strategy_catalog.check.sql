SELECT t AS missing_object
FROM unnest(ARRAY['strategy_catalog']) AS t
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.tables
    WHERE table_schema = 'deployment_strategies'
      AND table_name = t
);
