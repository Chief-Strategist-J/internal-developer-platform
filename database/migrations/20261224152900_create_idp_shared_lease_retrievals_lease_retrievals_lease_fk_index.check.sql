SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('secrets_management.idx_lease_retrievals_lease_fk') AND NOT indisvalid;
