-- migration:      20261215135100
-- description:    seed automated_rollback.rollback_reasons with the standard reasons
-- author:         platform-core
-- date:           2026-12-15T13:51:00Z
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

INSERT INTO automated_rollback.rollback_reasons (code, display_name, description, default_mode, sort_order, active)
VALUES
  ('error_rate_high', 'Error rate too high', 'Canary or new release errors exceed the stable baseline.', 'CANARY_ABORT', 10, TRUE),
  ('latency_high', 'Latency too high', 'p99 latency exceeds the allowed ratio against stable.', 'CANARY_ABORT', 20, TRUE),
  ('pods_crashing', 'Pods crashing', 'New pods restart or fail readiness.', 'CANARY_ABORT', 30, TRUE),
  ('wrong_behaviour', 'Wrong behaviour', 'A defect found after promotion.', 'POST_PROMOTION', 40, TRUE),
  ('security_issue', 'Security issue', 'A vulnerability or exposure found after promotion.', 'POST_PROMOTION', 50, TRUE)
ON CONFLICT (code) DO NOTHING;
