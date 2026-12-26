SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('image_security.idx_is_trans_scan_fk') AND NOT indisvalid;
