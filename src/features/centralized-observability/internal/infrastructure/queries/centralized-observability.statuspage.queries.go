/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STATUS PAGE QUERIES (V.3 role 12, DAT-002.25)

 1. Role:
    - Statements of status pages and share links.
 2. Invariants:
    - Only the hash of a token is stored or compared. Zero inline comments below this header.
*/
package queries

const (
	PageList = `SELECT public_id, name, components, version FROM centralized_observability.status_pages
	WHERE tenant_id = $1 AND public_id > $2 ORDER BY public_id LIMIT $3`
	PageGet      = `SELECT public_id, name, components, version FROM centralized_observability.status_pages WHERE tenant_id = $1 AND public_id = $2`
	PagePublicID = `SELECT public_id FROM centralized_observability.status_pages WHERE tenant_id = $1 AND id::text = $2`
	PageInsert   = `INSERT INTO centralized_observability.status_pages (tenant_id, id, public_id, name, components) VALUES ($1, $2, $3, $4, $5)`
	PageUpdate   = `UPDATE centralized_observability.status_pages SET name = $3, components = $4, version = version + 1
	WHERE tenant_id = $1 AND public_id = $2 AND version = $5`
	PageDelete = `DELETE FROM centralized_observability.status_pages WHERE tenant_id = $1 AND public_id = $2 AND version = $3`

	LinkList = `SELECT l.public_id, p.public_id, l.expires_at, l.revoked_at, l.created_at
	FROM centralized_observability.status_page_share_links l
	JOIN centralized_observability.status_pages p ON p.tenant_id = l.tenant_id AND p.id = l.page_id
	WHERE l.tenant_id = $1 AND p.public_id = $2
	AND ($4 = '' OR (l.created_at, l.public_id) < (SELECT created_at, public_id FROM centralized_observability.status_page_share_links
		WHERE tenant_id = $1 AND public_id = $4))
	ORDER BY l.created_at DESC, l.public_id DESC LIMIT $3`
	LinkInsert = `INSERT INTO centralized_observability.status_page_share_links (tenant_id, id, public_id, page_id, token_hash, expires_at, created_at)
	VALUES ($1::varchar, $2, $3, (SELECT id FROM centralized_observability.status_pages WHERE tenant_id = $1::varchar AND public_id = $4), $5, $6, $7)`
	LinkRevoke = `UPDATE centralized_observability.status_page_share_links SET revoked_at = NOW()
	WHERE tenant_id = $1 AND page_id = (SELECT id FROM centralized_observability.status_pages WHERE tenant_id = $1 AND public_id = $2)
	AND public_id = $3 AND revoked_at IS NULL`
	LinkResolve = `SELECT tenant_id, page_id::text FROM centralized_observability.status_page_share_links
	WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW()`
)
