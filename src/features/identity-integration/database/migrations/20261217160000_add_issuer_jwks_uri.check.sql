SELECT 'identity_issuers.jwks_uri' AS missing_object
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'identity_integration' AND table_name = 'identity_issuers' AND column_name = 'jwks_uri'
);

SELECT tenant_id, id AS jwks_uri_too_long
FROM identity_integration.identity_issuers
WHERE char_length(jwks_uri) > 2048;
