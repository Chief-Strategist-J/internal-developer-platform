SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('server_deployment.idx_outbox_events_subject') AND NOT indisvalid;
