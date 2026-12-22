SELECT 'sci_outbox_relay_select' AS missing_object
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_policies
    WHERE schemaname = 'source_control_integration'
      AND tablename = 'source_control_outbox'
      AND policyname = 'sci_outbox_relay_select'
      AND qual = '(deleted_at IS NULL)'
);
