SELECT 'build_settings.keep_images' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'deployment_orchestrator' AND table_name = 'build_settings' AND column_name = 'keep_images'
);
