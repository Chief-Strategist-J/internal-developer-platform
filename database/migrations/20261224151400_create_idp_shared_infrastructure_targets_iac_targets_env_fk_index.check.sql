SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('infrastructure_as_code.idx_iac_targets_env_fk') AND NOT indisvalid;
