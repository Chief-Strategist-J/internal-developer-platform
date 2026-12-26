SELECT 'cloud_connections.azure_tenant_id missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'azure_tenant_id'
)
UNION ALL
SELECT 'cloud_connections.azure_client_id missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'azure_client_id'
)
UNION ALL
SELECT 'cloud_connections.azure_subscription_id missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'azure_subscription_id'
)
UNION ALL
SELECT 'cloud_connections.base_url missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'base_url'
)
UNION ALL
SELECT 'cloud_connections.health_path missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'health_path'
)
UNION ALL
SELECT 'cloud_connections.allowed_private_cidr missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'allowed_private_cidr'
)
UNION ALL
SELECT 'cloud_connections.created_by missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'created_by'
)
UNION ALL
SELECT 'cloud_connections.changed_by missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'changed_by'
)
UNION ALL
SELECT 'cloud_connections.approved_by missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'approved_by'
)
UNION ALL
SELECT 'cloud_connections.approved_at missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'infrastructure_as_code' AND table_name = 'cloud_connections' AND column_name = 'approved_at'
);
