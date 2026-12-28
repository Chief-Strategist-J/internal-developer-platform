SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('environment_management.idx_em_environments_page') AND NOT indisvalid;
