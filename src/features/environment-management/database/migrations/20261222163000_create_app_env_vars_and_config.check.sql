SELECT 'environment_management.app_env_variables missing FORCE RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'environment_management' AND c.relname = 'app_env_variables'
      AND c.relrowsecurity AND c.relforcerowsecurity
)
UNION ALL
SELECT 'em_app_env_vars_no_plaintext_secret_ck missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'em_app_env_vars_no_plaintext_secret_ck'
      AND conrelid = 'environment_management.app_env_variables'::regclass
      AND convalidated
);
