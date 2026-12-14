SELECT 'slo_outbox_events_relay_select' AS missing_policy
WHERE NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = 'slo_management' AND policyname = 'slo_outbox_events_relay_select');
