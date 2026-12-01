/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HEALTH CHECKS INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports only HealthChecksModule and BuildModule constructor.
*/
package healthchecks

import "context"

type HealthBridgeProvider interface {
	CheckReadiness(ctx context.Context) bool
}
