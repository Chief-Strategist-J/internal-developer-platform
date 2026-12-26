SELECT 'iac_conn_provider_ck missing or not validated' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'iac_conn_provider_ck'
      AND conrelid = 'infrastructure_as_code.cloud_connections'::regclass
      AND convalidated
);
