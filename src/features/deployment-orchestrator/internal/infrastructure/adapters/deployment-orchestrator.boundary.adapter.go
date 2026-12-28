/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR ERROR BOUNDARY (OB-32a)

 1. Role:
    - Keeps the mapped error message and type while carrying the external cause with its stack.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import "internal-developer-platform/src/infra/observability/instrument"

type boundaryError struct {
	error
	cause error
}

func (e boundaryError) Unwrap() []error { return []error{e.error, e.cause} }

func atBoundary(mapped, raw error) error {
	return boundaryError{error: mapped, cause: instrument.FromExternal(raw)}
}
