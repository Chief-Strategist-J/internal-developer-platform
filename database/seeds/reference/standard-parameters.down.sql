-- Cleanup for standard-parameters.sql: removes exactly the natural keys that file upserts.

DELETE FROM deployment_strategies.strategy_catalog WHERE key IN ('rolling', 'canary', 'blue-green');
DELETE FROM automated_rollback.rollback_reasons WHERE code IN ('error_rate_high', 'latency_high', 'pods_crashing', 'wrong_behaviour', 'security_issue');
