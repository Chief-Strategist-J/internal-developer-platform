SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('deployment_strategies.idx_ds_exec_plan_fk') AND NOT indisvalid;
