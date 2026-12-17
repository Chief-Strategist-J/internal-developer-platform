/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PUBLIC EXPORT BARREL (V.3 role 13, X-05)

1. Purpose:
   - Publishes the Module and the per-tenant SCM target port, type and constants that src/app bridges implement and use; the feature exposes no cross-feature provider.
2. Invariants:
   - Zero internal types or Service() accessors exported.
   - Zero inline comments below this header.
*/

package infrastructureascode

import (
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
)

type (
	Module        = InfrastructureAsCodeModule
	SCMTarget     = contracts.SCMTarget
	SCMTargetPort = ports.SCMTargetPort
)

const SCMServiceRef = contracts.SCMServiceRef

const (
	SCMProviderGitHub = contracts.SCMProviderGitHub
	SCMProviderGitLab = contracts.SCMProviderGitLab
)
