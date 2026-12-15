-- Standard parameters (reference data only). ONE reviewable definition file; every value below needs owner approval.
-- Idempotent: each row is upserted by its natural key. Global rows (no tenant_id). No business entities.
-- Apply with scripts/migrate/seed-reference.sh; remove with standard-parameters.down.sql (same script, --down).

INSERT INTO deployment_strategies.strategy_catalog (key, display_name, description, plan_strategy_type, parameters, sort_order, active)
VALUES
  ('rolling', 'Rolling update', 'Replaces pods gradually; no rollout plan is needed.', NULL,
   '{"maxSurgePercent": 25, "maxUnavailablePercent": 25, "minReadySeconds": 10, "progressDeadlineSeconds": 600}'::jsonb, 10, TRUE),
  ('canary', 'Canary', 'Shifts traffic in weighted steps with analysis between steps.', 'CANARY',
   '{"steps": [{"weightPct": 10, "pauseSeconds": 300}, {"weightPct": 25, "pauseSeconds": 300}, {"weightPct": 50, "pauseSeconds": 300}, {"weightPct": 100, "pauseSeconds": 0}], "analysis": {"errorRatioMax": 0.01, "latencyP99RatioMax": 1.5, "minSamples": 100, "windowSeconds": 300}, "failureThresholdPct": 1.0}'::jsonb, 20, TRUE),
  ('blue-green', 'Blue-green', 'Starts the new version beside the old one and switches all traffic after a pause.', 'BLUE_GREEN',
   '{"previewReplicaPercent": 100, "promotionPauseSeconds": 300, "scaleDownDelaySeconds": 300, "autoPromotion": false}'::jsonb, 30, TRUE)
ON CONFLICT (key) DO UPDATE SET
  display_name = EXCLUDED.display_name, description = EXCLUDED.description, plan_strategy_type = EXCLUDED.plan_strategy_type,
  parameters = EXCLUDED.parameters, sort_order = EXCLUDED.sort_order, active = EXCLUDED.active, updated_at = NOW();

INSERT INTO automated_rollback.rollback_reasons (code, display_name, description, default_mode, sort_order, active)
VALUES
  ('error_rate_high', 'Error rate too high', 'Canary or new release errors exceed the stable baseline.', 'CANARY_ABORT', 10, TRUE),
  ('latency_high', 'Latency too high', 'p99 latency exceeds the allowed ratio against stable.', 'CANARY_ABORT', 20, TRUE),
  ('pods_crashing', 'Pods crashing', 'New pods restart or fail readiness.', 'CANARY_ABORT', 30, TRUE),
  ('wrong_behaviour', 'Wrong behaviour', 'A defect found after promotion.', 'POST_PROMOTION', 40, TRUE),
  ('security_issue', 'Security issue', 'A vulnerability or exposure found after promotion.', 'POST_PROMOTION', 50, TRUE)
ON CONFLICT (code) DO UPDATE SET
  display_name = EXCLUDED.display_name, description = EXCLUDED.description, default_mode = EXCLUDED.default_mode,
  sort_order = EXCLUDED.sort_order, active = EXCLUDED.active, updated_at = NOW();
