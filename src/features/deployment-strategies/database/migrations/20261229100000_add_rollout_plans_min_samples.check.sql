SELECT 'rollout_plans.min_samples missing' AS violation
WHERE NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'deployment_strategies' AND table_name = 'rollout_plans' AND column_name = 'min_samples');
