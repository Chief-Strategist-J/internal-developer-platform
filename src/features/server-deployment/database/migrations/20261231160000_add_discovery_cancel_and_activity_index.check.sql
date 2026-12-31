SELECT 'idx_outbox_events_aggregate' AS violation
WHERE to_regclass('server_deployment.idx_outbox_events_aggregate') IS NULL;
