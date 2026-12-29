/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR NETWORK PUBLIC SURFACE (V.3 role 13, X-05)

  - The bridge type a composition root implements to publish a deployed application.
*/
package deploymentorchestrator

import (
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
)

type (
	AppNetworkPublication = contracts.AppNetworkPublication
	AppNetworkBridge      = ports.AppNetworkPort
	ServicePublication    = contracts.ServicePublication
)
