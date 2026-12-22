SELECT 'infrastructure_as_code.terraform_workspaces missing FORCE RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'infrastructure_as_code' AND c.relname = 'terraform_workspaces'
      AND c.relrowsecurity AND c.relforcerowsecurity
)
UNION ALL
SELECT 'iac_ws_vars_no_plaintext_secret_ck missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'iac_ws_vars_no_plaintext_secret_ck'
      AND conrelid = 'infrastructure_as_code.workspace_variables'::regclass
      AND convalidated
);
