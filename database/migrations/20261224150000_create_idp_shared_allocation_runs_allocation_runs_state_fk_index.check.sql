SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('cost_allocation.idx_allocation_runs_state_fk') AND NOT indisvalid;
