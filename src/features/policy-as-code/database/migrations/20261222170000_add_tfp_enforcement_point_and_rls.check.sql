SELECT 'policy_as_code.terraform_plan_checks missing FORCE RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'policy_as_code' AND c.relname = 'terraform_plan_checks'
      AND c.relrowsecurity AND c.relforcerowsecurity
)
UNION ALL
SELECT 'policy_as_code.policies missing FORCE RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'policy_as_code' AND c.relname = 'policies'
      AND c.relrowsecurity AND c.relforcerowsecurity
);
