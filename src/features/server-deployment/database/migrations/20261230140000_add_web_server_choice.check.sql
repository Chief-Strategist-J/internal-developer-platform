SELECT 'setup_runs.install_kubernetes' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'server_deployment' AND table_name = 'setup_runs' AND column_name = 'install_kubernetes'
);
