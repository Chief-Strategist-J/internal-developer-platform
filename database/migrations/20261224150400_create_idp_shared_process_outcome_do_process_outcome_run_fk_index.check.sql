SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('deployment_orchestrator.idx_do_process_outcome_run_fk') AND NOT indisvalid;
