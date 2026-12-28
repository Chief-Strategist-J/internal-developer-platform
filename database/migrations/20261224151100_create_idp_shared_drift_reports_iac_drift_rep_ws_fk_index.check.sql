SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('infrastructure_as_code.idx_iac_drift_rep_ws_fk') AND NOT indisvalid;
