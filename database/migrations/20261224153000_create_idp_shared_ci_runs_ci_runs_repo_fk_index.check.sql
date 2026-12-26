SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('source_control_integration.idx_ci_runs_repo_fk') AND NOT indisvalid;
