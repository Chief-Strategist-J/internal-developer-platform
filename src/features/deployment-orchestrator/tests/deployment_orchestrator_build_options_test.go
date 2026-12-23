/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD OPTIONS TESTS (V.3 role 04)

 1. Role:
    - Verifies the build options read model agrees with the admission switches: reasons when off, local-host target for the host executor, default mode selection.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

func buildOptionFor(opts contracts.BuildOptions, mode string) contracts.BuildOption {
	for _, o := range opts.Options {
		if o.Mode == mode {
			return o
		}
	}
	return contracts.BuildOption{}
}
