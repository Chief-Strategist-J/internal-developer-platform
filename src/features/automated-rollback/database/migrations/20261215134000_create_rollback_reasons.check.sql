SELECT t AS missing_object
FROM unnest(ARRAY['rollback_reasons']) AS t
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.tables
    WHERE table_schema = 'automated_rollback'
      AND table_name = t
);
