SELECT indexrelid::regclass FROM pg_index WHERE indexrelid = to_regclass('gitops_reconciliation.idx_gitops_reconciliations_page') AND NOT indisvalid;
