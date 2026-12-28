SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('environment_management.idx_cross_env_flows_page') AND NOT indisvalid;
