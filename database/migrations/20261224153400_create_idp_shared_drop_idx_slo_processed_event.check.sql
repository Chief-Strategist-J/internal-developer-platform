SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('slo_management.idx_slo_processed_event') AND NOT indisvalid;
