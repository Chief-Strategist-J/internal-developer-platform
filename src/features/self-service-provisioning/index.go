/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING INDEX (V.3 role 13, X-05)

 1. Role:
    - Public feature entrypoint exporting Module metadata only.
 2. Invariants:
    - Zero internal services, ports, or DTOs exported outside the feature.
*/
package selfserviceprovisioning

import "context"

type ProvisioningBridgeProvider interface {
	CountTenantClusters(ctx context.Context, tenantID string) (int, error)
}
