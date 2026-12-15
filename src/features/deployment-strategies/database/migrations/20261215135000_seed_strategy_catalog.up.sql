-- migration:      20261215135000
-- description:    seed deployment_strategies.strategy_catalog with the standard strategies and their parameters
-- author:         platform-core
-- date:           2026-12-15T13:50:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         REFERENCE-SEED

SET lock_timeout = '3s';
SET statement_timeout = '10s';

INSERT INTO deployment_strategies.strategy_catalog (key, display_name, description, plan_strategy_type, parameters, sort_order, active)
VALUES
  ('rolling', 'Rolling update', 'Replaces pods gradually; no rollout plan is needed.', NULL,
   '{"defaultReplicas": 2, "maxSurgePercent": 25, "maxUnavailablePercent": 25, "minReadySeconds": 10, "progressDeadlineSeconds": 600}'::jsonb, 10, TRUE),
  ('canary', 'Canary', 'Shifts traffic in weighted steps with analysis between steps.', 'CANARY',
   '{"defaultReplicas": 3, "steps": [{"weightPct": 10, "pauseSeconds": 300}, {"weightPct": 25, "pauseSeconds": 300}, {"weightPct": 50, "pauseSeconds": 300}, {"weightPct": 100, "pauseSeconds": 0}], "analysis": {"errorRatioMax": 0.01, "latencyP99RatioMax": 1.5, "minSamples": 100, "windowSeconds": 300}, "failureThresholdPct": 1.0}'::jsonb, 20, TRUE),
  ('blue-green', 'Blue-green', 'Starts the new version beside the old one and switches all traffic after a pause.', 'BLUE_GREEN',
   '{"defaultReplicas": 2, "previewReplicaPercent": 100, "promotionPauseSeconds": 300, "scaleDownDelaySeconds": 300, "autoPromotion": false}'::jsonb, 30, TRUE),
  ('progressive-mesh', 'Progressive mesh', 'Shifts traffic gradually through the service mesh with analysis.', 'PROGRESSIVE_MESH',
   '{"defaultReplicas": 3, "steps": [{"weightPct": 5, "pauseSeconds": 300}, {"weightPct": 20, "pauseSeconds": 300}, {"weightPct": 50, "pauseSeconds": 300}, {"weightPct": 100, "pauseSeconds": 0}], "analysis": {"errorRatioMax": 0.01, "latencyP99RatioMax": 1.5, "minSamples": 100, "windowSeconds": 300}}'::jsonb, 40, TRUE)
ON CONFLICT (key) DO NOTHING;
