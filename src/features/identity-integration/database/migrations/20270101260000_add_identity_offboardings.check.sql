SELECT 'identity_offboardings' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'identity_integration' AND table_name = 'identity_offboardings'
);
