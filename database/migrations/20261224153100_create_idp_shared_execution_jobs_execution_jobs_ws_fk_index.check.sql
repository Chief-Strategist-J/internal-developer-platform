SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('source_control_integration.idx_execution_jobs_ws_fk') AND NOT indisvalid;
