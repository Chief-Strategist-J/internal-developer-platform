/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GKE TEST SUPPORT (V.3 role 14)

 1. Role:
    - An httptest server standing in for the external GKE REST API, and the fail-closed checks of the tenant GKE adapter.
 2. Invariants:
    - The double stands in only for the external cloud API; every platform store in these tests is real Postgres.
*/
package tests

import (
	"strings"
)

const (
	gkeTestToken   = "gke-test-token"
	gkeTestProject = "gcp-test-project"
	gkeTestOp      = "operation-1"
)

func pathSegmentAfter(path, marker string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == marker && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
