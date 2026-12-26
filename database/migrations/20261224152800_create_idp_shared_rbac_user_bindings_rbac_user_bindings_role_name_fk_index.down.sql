SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS role_based_access_control.idx_rbac_user_bindings_role_name_fk;
