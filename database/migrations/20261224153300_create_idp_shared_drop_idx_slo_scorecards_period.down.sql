SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_slo_scorecards_period ON slo_management.slo_monthly_scorecards (tenant_id, period_month);
