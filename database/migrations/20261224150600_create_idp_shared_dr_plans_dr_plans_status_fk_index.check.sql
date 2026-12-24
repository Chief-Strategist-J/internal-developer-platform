SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('disaster_recovery.idx_dr_plans_status_fk') AND NOT indisvalid;
