SELECT 'image_security.runtime_digest_inventory.image_repository is missing' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'image_security'
      AND table_name = 'runtime_digest_inventory'
      AND column_name = 'image_repository'
);
