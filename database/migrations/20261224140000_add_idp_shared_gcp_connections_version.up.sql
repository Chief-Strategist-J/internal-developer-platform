-- migration:      20261224140000
-- description:    version GCP connections for If-Match
-- author:         platform-core
-- date:           2026-12-24T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN with constant default

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE self_service_provisioning.gcp_connections ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1;
