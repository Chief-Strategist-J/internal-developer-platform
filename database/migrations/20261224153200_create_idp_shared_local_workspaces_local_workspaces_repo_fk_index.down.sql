SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS source_control_integration.idx_local_workspaces_repo_fk;
