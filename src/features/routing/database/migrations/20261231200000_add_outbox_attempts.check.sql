SELECT 'routing.outbox.attempts' AS missing_column
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'routing' AND table_name = 'outbox' AND column_name = 'attempts'
);
