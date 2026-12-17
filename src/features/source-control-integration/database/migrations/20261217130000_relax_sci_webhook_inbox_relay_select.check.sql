SELECT 'sci_webhook_inbox_relay_select' AS missing_object
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_policies
    WHERE schemaname = 'source_control_integration'
      AND tablename = 'webhook_inbox'
      AND policyname = 'sci_webhook_inbox_relay_select'
      AND qual = '(deleted_at IS NULL)'
);
