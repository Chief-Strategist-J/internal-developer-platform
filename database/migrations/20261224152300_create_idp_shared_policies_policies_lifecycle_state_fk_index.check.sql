SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('policy_as_code.idx_policies_lifecycle_state_fk') AND NOT indisvalid;
