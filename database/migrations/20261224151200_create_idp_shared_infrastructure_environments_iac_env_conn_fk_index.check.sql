SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('infrastructure_as_code.idx_iac_env_conn_fk') AND NOT indisvalid;
