SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('policy_as_code.idx_policy_state_transitions_to_status_fk') AND NOT indisvalid;
