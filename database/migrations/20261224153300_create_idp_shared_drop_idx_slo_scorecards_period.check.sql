SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('slo_management.idx_slo_scorecards_period') AND NOT indisvalid;
