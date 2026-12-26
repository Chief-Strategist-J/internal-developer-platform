SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('kubernetes_workload_provisioning.idx_workload_provisions_page') AND NOT indisvalid;
