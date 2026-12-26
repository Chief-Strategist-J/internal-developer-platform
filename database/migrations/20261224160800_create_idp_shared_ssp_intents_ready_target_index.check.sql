SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('self_service_provisioning.idx_ssp_intents_ready_target') AND NOT indisvalid;
