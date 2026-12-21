-- description:    force row-level security on deployment_strategies tenant tables (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.rollout_plans FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.rollout_executions ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.rollout_executions FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.rollout_analysis_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_strategies.rollout_analysis_runs FORCE ROW LEVEL SECURITY;
