SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'deployment_strategies'
  AND c.relname IN ('rollout_plans', 'rollout_executions', 'rollout_analysis_runs')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
