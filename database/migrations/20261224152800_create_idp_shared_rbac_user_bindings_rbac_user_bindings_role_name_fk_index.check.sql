SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('role_based_access_control.idx_rbac_user_bindings_role_name_fk') AND NOT indisvalid;
