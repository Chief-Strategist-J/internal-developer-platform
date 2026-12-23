SELECT 'image_security.registries missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'image_security'
      AND c.relname = 'registries'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'image_security.images missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'image_security'
      AND c.relname = 'images'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'is_images_registry_fk missing ON DELETE RESTRICT' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'is_images_registry_fk'
      AND conrelid = 'image_security.images'::regclass
      AND confdeltype = 'r'
      AND convalidated
);
