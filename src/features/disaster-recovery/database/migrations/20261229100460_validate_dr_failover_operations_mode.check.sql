SELECT 'dr_failover_ops_mode_ck missing or incomplete' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'dr_failover_ops_mode_ck' AND conrelid = 'disaster_recovery.dr_failover_operations'::regclass
      AND pg_get_constraintdef(oid) LIKE '%''FAILOVER''%' AND convalidated
);
