/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only the module, BuildModule and its configuration.
 2. Invariants:
    - Only src/app/ and src/main.go may import this root package (L-01, X-05).
    - Zero inline comments below this header.
*/
package centralizedobservability

import "internal-developer-platform/src/features/centralized-observability/internal/contracts"

type Config = contracts.Config
