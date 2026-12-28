SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS gitops_reconciliation.idx_gitops_reconciliations_page;
