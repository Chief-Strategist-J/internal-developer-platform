SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('identity_integration.idx_identity_outbox_pending') AND NOT indisvalid;
