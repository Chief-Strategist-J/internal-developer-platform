SELECT 'network_changes runner policy missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_policies WHERE schemaname = 'routing' AND tablename = 'network_changes' AND policyname = 'network_changes_runner'
);
