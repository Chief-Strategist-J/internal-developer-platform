SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('deployment_orchestrator.idx_do_build_artifacts_build_fk') AND NOT indisvalid;
