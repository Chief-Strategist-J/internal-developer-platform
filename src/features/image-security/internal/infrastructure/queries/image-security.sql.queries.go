/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY INTEGRITY QUERIES (V.3 role 10, DC-12, T-25)

 1. Role:
    - Defines FLOW_CHECK_* SQL integrity queries for invariants a single-row CHECK cannot express.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	FlowCheckImageSecurityScansWithoutTransitions = `
		SELECT s.id
		FROM image_security.image_scans s
		LEFT JOIN image_security.image_scan_transitions t ON t.scan_id = s.id
		WHERE t.id IS NULL`

	FlowCheckImageSecurityStaleRuntimeDigests = `
		SELECT id, tenant_id, namespace, workload_name, slot, image_digest
		FROM image_security.runtime_digest_inventory
		WHERE last_scanned_at < NOW() - ($1::interval)`
)
