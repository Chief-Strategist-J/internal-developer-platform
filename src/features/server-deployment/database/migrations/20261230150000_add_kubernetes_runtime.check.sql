SELECT 'releases.runtime' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'server_deployment' AND table_name = 'releases' AND column_name = 'runtime'
);
