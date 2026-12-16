SELECT k AS missing_object
FROM unnest(ARRAY['error_rate_high', 'latency_high', 'pods_crashing', 'wrong_behaviour', 'security_issue']) AS k
WHERE NOT EXISTS (SELECT 1 FROM automated_rollback.rollback_reasons r WHERE r.code = k);
