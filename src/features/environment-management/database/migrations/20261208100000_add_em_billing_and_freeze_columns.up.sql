-- migration:      20261208100000
-- description:    add billing_account on environments, freeze_windows on env_classes, approver metadata on access_requests
-- author:         platform-core
-- date:           2026-12-08T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (metadata-only ADD COLUMN IF NOT EXISTS with defaults)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         ALTER

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE environment_management.environments
    ADD COLUMN IF NOT EXISTS billing_account VARCHAR(128) NOT NULL DEFAULT '';

ALTER TABLE environment_management.env_classes
    ADD COLUMN IF NOT EXISTS freeze_windows JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE environment_management.access_requests
    ADD COLUMN IF NOT EXISTS approver VARCHAR(256) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ;
