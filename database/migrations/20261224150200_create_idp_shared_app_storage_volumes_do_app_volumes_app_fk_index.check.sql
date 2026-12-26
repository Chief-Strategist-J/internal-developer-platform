SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('deployment_orchestrator.idx_do_app_volumes_app_fk') AND NOT indisvalid;
