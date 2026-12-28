SELECT 'routing.gitops_allowed_hosts missing' AS violation
WHERE to_regclass('routing.gitops_allowed_hosts') IS NULL;
