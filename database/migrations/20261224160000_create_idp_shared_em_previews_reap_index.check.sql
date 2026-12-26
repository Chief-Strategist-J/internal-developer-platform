SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('environment_management.idx_em_previews_reap') AND NOT indisvalid;
