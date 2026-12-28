SELECT 'deployment_strategies.rollout_events missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('deployment_strategies.rollout_events') AND relforcerowsecurity
);
