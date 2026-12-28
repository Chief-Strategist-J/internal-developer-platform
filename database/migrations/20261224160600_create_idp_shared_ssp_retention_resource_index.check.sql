SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('self_service_provisioning.idx_ssp_retention_resource') AND NOT indisvalid;
