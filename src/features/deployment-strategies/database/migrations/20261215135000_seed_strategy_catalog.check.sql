SELECT k AS missing_object
FROM unnest(ARRAY['rolling', 'canary', 'blue-green', 'progressive-mesh']) AS k
WHERE NOT EXISTS (SELECT 1 FROM deployment_strategies.strategy_catalog c WHERE c.key = k);
