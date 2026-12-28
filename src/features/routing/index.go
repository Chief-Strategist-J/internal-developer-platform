/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing INDEX (V.3 role 13)

  - Public surface: the Module and the port types its bridges implement.
*/
package routing

import "internal-developer-platform/src/features/routing/internal/infrastructure/ports"

type (
	ServiceRef    = ports.ServiceRef
	HealthSample  = ports.HealthSample
	MeshServices  = ports.MeshServicePort
	RolloutHosts  = ports.RolloutHostGuardPort
	TrafficHealth = ports.TrafficHealthPort
	AppDirectory  = ports.AppDirectoryPort
)
