SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('deployment_orchestrator.idx_app_deployments_awaiting_approval') AND NOT indisvalid;
