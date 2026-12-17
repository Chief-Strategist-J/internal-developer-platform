-- migration:      20261217160000
-- description:    drop identity_issuers.jwks_uri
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

ALTER TABLE IF EXISTS identity_integration.identity_issuers
    DROP CONSTRAINT IF EXISTS is_iss_jwks_uri_len_ck,
    DROP COLUMN IF EXISTS jwks_uri;
