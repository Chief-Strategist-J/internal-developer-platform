-- migration:      20261209150000
-- description:    revert per-tenant rollback settings tables (drops tenant override data: review before running)

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP TABLE IF EXISTS automated_rollback.rollback_settings_history;
DROP TABLE IF EXISTS automated_rollback.rollback_settings;
DROP FUNCTION IF EXISTS automated_rollback.forbid_settings_history_mutation();
