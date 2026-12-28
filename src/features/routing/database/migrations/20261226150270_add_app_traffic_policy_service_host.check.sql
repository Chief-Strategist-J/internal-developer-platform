SELECT 'routing.app_traffic_policies.service_host missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns WHERE table_schema = 'routing' AND table_name = 'app_traffic_policies' AND column_name = 'service_host'
);
