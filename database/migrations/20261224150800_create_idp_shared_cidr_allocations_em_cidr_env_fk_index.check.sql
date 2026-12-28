SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('environment_management.idx_em_cidr_env_fk') AND NOT indisvalid;
