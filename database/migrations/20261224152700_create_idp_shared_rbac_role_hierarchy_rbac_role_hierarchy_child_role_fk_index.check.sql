SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('role_based_access_control.idx_rbac_role_hierarchy_child_role_fk') AND NOT indisvalid;
