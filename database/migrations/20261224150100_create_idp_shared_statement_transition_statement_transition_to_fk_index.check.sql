SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('cost_allocation.idx_statement_transition_to_fk') AND NOT indisvalid;
