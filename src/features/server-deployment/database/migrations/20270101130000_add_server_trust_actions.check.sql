SELECT 'server_trust_actions_columns' AS violation
WHERE (
    SELECT count(*) FROM information_schema.columns
    WHERE table_schema = 'server_deployment'
      AND ((table_name = 'servers' AND column_name IN ('discover_on_trust', 'set_up_on_trust'))
        OR (table_name = 'server_logs' AND column_name = 'stderr'))
) <> 3;
