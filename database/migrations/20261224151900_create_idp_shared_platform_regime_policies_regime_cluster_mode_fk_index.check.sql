SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('platform_regime.idx_fk_regime_cluster_mode_fk') AND NOT indisvalid;
