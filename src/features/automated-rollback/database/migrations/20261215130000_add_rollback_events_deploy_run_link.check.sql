SELECT col AS missing_object
FROM unnest(ARRAY['deploy_run_id', 'image_digest']) AS col
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'automated_rollback'
      AND table_name = 'rollback_events'
      AND column_name = col
);
