SELECT 'identity_issuers.jwks_uri' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'identity_integration' AND table_name = 'identity_issuers' AND column_name = 'jwks_uri'
)
UNION ALL
SELECT tenant_id || ':' || id AS violation
FROM identity_integration.identity_issuers
WHERE char_length(jwks_uri) > 2048;
