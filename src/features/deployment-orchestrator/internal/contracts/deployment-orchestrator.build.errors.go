/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD ERRORS (V.3 role 04, O-30)

 1. Role:
    - Typed sentinel errors for the durable build queue: a lost claim and a retryable (transient) build failure.
 2. Invariants:
    - Adapters wrap ErrBuildTransient to mark an error retryable; the service releases the run for the next poll instead of failing it.
    - Zero inline comments below this header.
*/
package contracts

import "errors"

var (
	ErrBuildClaimLost = errors.New(RuleBuildClaimLost + ": " + MsgBuildClaimLost)
	ErrBuildTransient = errors.New(RuleBuildTransient + ": " + MsgBuildTransient)
)
