SELECT 'identity_group_mappings.created_by' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'identity_integration' AND table_name = 'identity_group_mappings' AND column_name = 'created_by'
);
