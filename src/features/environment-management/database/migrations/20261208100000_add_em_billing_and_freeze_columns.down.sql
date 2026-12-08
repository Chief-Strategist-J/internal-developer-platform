-- migration:      20261208100000
-- description:    revert billing_account, freeze_windows, and access_requests approver columns
-- author:         platform-core
-- date:           2026-12-08T10:00:00Z

ALTER TABLE environment_management.access_requests
    DROP COLUMN IF EXISTS approved_at,
    DROP COLUMN IF EXISTS approver;

ALTER TABLE environment_management.env_classes
    DROP COLUMN IF EXISTS freeze_windows;

ALTER TABLE environment_management.environments
    DROP COLUMN IF EXISTS billing_account;
