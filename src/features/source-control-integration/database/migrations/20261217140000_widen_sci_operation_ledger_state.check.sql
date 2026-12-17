SELECT 'operation_ledger.state' AS missing_object
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'source_control_integration'
      AND table_name = 'operation_ledger'
      AND column_name = 'state'
      AND character_maximum_length >= 20
);
