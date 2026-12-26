SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('kubernetes_workload_provisioning.idx_fk_workload_provisions_strategy_fk') AND NOT indisvalid;
