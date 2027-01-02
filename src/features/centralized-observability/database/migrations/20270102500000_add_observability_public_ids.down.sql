SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS probe_regions_keep_public_id ON centralized_observability.probe_regions;
ALTER TABLE centralized_observability.probe_regions DROP COLUMN IF EXISTS public_id;
DROP TRIGGER IF EXISTS status_pages_keep_public_id ON centralized_observability.status_pages;
ALTER TABLE centralized_observability.status_pages DROP COLUMN IF EXISTS public_id;
DROP TRIGGER IF EXISTS status_page_share_links_keep_public_id ON centralized_observability.status_page_share_links;
ALTER TABLE centralized_observability.status_page_share_links DROP COLUMN IF EXISTS public_id;
DROP FUNCTION IF EXISTS centralized_observability.keep_public_id();
