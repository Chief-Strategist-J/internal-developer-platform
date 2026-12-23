-- migration:      20261217160000
-- description:    add identity_issuers.jwks_uri so the registered JWKS location survives a reload
-- author:         platform-core
-- date:           2026-12-17T16:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE identity_integration.identity_issuers
    ADD COLUMN IF NOT EXISTS jwks_uri text NOT NULL DEFAULT '';

ALTER TABLE identity_integration.identity_issuers
    DROP CONSTRAINT IF EXISTS is_iss_jwks_uri_len_ck;
ALTER TABLE identity_integration.identity_issuers
    ADD CONSTRAINT is_iss_jwks_uri_len_ck CHECK (char_length(jwks_uri) <= 2048);
