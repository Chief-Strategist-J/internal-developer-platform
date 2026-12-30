ALTER TABLE image_security.runtime_digest_inventory ADD COLUMN IF NOT EXISTS image_repository VARCHAR(255) NOT NULL DEFAULT '';
