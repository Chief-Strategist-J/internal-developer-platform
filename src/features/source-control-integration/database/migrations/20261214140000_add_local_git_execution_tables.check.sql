SELECT item AS missing_object
FROM unnest(ARRAY[
    'source_control_integration.local_workspaces',
    'source_control_integration.execution_jobs',
    'source_control_integration.execution_logs'
]) AS item
WHERE to_regclass(item) IS NULL
UNION ALL
SELECT col AS missing_object
FROM unnest(ARRAY['dead_lettered_at', 'last_error', 'traceparent']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'source_control_integration'
      AND table_name = 'webhook_inbox'
      AND column_name = col
);
