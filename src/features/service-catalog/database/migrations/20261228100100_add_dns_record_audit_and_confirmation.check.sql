SELECT 'service_catalog.domain_dns_records audit column or trigger missing' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = to_regclass('service_catalog.domain_dns_records') AND tgname = 'domain_dns_records_touch_trg')
   OR NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = to_regclass('service_catalog.domain_dns_records') AND attname = 'updated_by' AND NOT attisdropped);
