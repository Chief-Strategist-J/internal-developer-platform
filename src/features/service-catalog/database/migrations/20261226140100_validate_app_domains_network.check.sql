SELECT con AS unvalidated_constraint
FROM unnest(ARRAY['sc_domains_dns_provider_ck','sc_domains_gateway_fmt_ck']) AS con
WHERE NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = con AND convalidated);
