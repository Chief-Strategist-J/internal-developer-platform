SELECT 'policies.applies_to_providers' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'policy_as_code' AND table_name = 'policies' AND column_name = 'applies_to_providers'
)
UNION ALL
SELECT 'policies.applies_to_tiers' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'policy_as_code' AND table_name = 'policies' AND column_name = 'applies_to_tiers'
)
UNION ALL
SELECT 'policies.rule' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'policy_as_code' AND table_name = 'policies' AND column_name = 'rule'
);
