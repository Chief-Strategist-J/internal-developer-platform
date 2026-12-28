SELECT 'domain_dns_records_state_ck not validated' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'domain_dns_records_state_ck' AND convalidated);
