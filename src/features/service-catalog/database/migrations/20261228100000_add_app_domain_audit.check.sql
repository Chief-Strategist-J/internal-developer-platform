SELECT 'service_catalog.app_domains audit column or trigger missing' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = to_regclass('service_catalog.app_domains') AND tgname = 'app_domains_touch_trg')
   OR NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = to_regclass('service_catalog.app_domains') AND attname = 'updated_by' AND NOT attisdropped);
