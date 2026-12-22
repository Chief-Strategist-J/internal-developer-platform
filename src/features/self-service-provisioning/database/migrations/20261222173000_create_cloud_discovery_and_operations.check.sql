SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'self_service_provisioning'
  AND c.relname IN ('cloud_resources', 'cloud_resource_history', 'cloud_operations', 'cluster_infrastructure_links')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
