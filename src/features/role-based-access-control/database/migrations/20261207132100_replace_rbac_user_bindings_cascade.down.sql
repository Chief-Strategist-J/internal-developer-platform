-- forward-only: restoring ON DELETE CASCADE on role_based_access_control.rbac_user_bindings violates Data Contract v2.0 DC-18
SET lock_timeout = '3s';
SET statement_timeout = '5min';
SELECT 1;
