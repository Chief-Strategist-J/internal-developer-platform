-- migration:      20270102500000
-- description:    add random public_id to probe regions, status pages and share links (DC-20, DC-21)
-- author:         platform-core
-- date:           2027-01-02T12:00:00Z
-- reversible:     YES
-- lock_impact:    MEDIUM (table rewrite of three small new tables)
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN | UNIQUE | CHECK | IMMUTABILITY TRIGGER

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE OR REPLACE FUNCTION centralized_observability.keep_public_id() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.public_id <> OLD.public_id THEN
        RAISE EXCEPTION 'public_id is immutable';
    END IF;
    RETURN NEW;
END $$;

ALTER TABLE centralized_observability.probe_regions ADD COLUMN IF NOT EXISTS public_id VARCHAR(128) NOT NULL DEFAULT 'opr_' || replace(gen_random_uuid()::text, '-', '');
ALTER TABLE centralized_observability.probe_regions DROP CONSTRAINT IF EXISTS probe_regions_public_id_uk;
ALTER TABLE centralized_observability.probe_regions ADD CONSTRAINT probe_regions_public_id_uk UNIQUE (public_id);
ALTER TABLE centralized_observability.probe_regions DROP CONSTRAINT IF EXISTS probe_regions_public_id_ck;
ALTER TABLE centralized_observability.probe_regions ADD CONSTRAINT probe_regions_public_id_ck CHECK (public_id ~ '^opr_[0-9a-f]{32}$');
DROP TRIGGER IF EXISTS probe_regions_keep_public_id ON centralized_observability.probe_regions;
CREATE TRIGGER probe_regions_keep_public_id BEFORE UPDATE ON centralized_observability.probe_regions
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.keep_public_id();

ALTER TABLE centralized_observability.status_pages ADD COLUMN IF NOT EXISTS public_id VARCHAR(128) NOT NULL DEFAULT 'osp_' || replace(gen_random_uuid()::text, '-', '');
ALTER TABLE centralized_observability.status_pages DROP CONSTRAINT IF EXISTS status_pages_public_id_uk;
ALTER TABLE centralized_observability.status_pages ADD CONSTRAINT status_pages_public_id_uk UNIQUE (public_id);
ALTER TABLE centralized_observability.status_pages DROP CONSTRAINT IF EXISTS status_pages_public_id_ck;
ALTER TABLE centralized_observability.status_pages ADD CONSTRAINT status_pages_public_id_ck CHECK (public_id ~ '^osp_[0-9a-f]{32}$');
DROP TRIGGER IF EXISTS status_pages_keep_public_id ON centralized_observability.status_pages;
CREATE TRIGGER status_pages_keep_public_id BEFORE UPDATE ON centralized_observability.status_pages
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.keep_public_id();

ALTER TABLE centralized_observability.status_page_share_links ADD COLUMN IF NOT EXISTS public_id VARCHAR(128) NOT NULL DEFAULT 'osl_' || replace(gen_random_uuid()::text, '-', '');
ALTER TABLE centralized_observability.status_page_share_links DROP CONSTRAINT IF EXISTS status_page_share_links_public_id_uk;
ALTER TABLE centralized_observability.status_page_share_links ADD CONSTRAINT status_page_share_links_public_id_uk UNIQUE (public_id);
ALTER TABLE centralized_observability.status_page_share_links DROP CONSTRAINT IF EXISTS status_page_share_links_public_id_ck;
ALTER TABLE centralized_observability.status_page_share_links ADD CONSTRAINT status_page_share_links_public_id_ck CHECK (public_id ~ '^osl_[0-9a-f]{32}$');
DROP TRIGGER IF EXISTS status_page_share_links_keep_public_id ON centralized_observability.status_page_share_links;
CREATE TRIGGER status_page_share_links_keep_public_id BEFORE UPDATE ON centralized_observability.status_page_share_links
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.keep_public_id();
