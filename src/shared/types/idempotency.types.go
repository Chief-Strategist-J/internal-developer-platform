/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED IDEMPOTENCY VALUE TYPES

1. Purpose:
   - Pure domain-neutral data transfer types shared between storage repositories (src/infra/db)
     and HTTP idempotency middleware (src/infra/middleware) without circular imports.
2. Invariants:
   - Strictly typed structs only; zero IO, zero untyped any containers.
*/
package types

type IdempotencyOutcome int

const (
	IdempotencyOutcomeAcquired IdempotencyOutcome = iota
	IdempotencyOutcomeReplay
	IdempotencyOutcomeInProgress
	IdempotencyOutcomeReused
	IdempotencyOutcomePendingConfirmation
)

type IdempotencyScope struct {
	PrincipalID string
	RouteTpl    string
	Key         string
	Fingerprint string
}

type IdempotencyCompleteInput struct {
	Scope       IdempotencyScope
	Fence       int64
	StatusCode  int
	Headers     map[string]string
	Body        []byte
	OperationID string
}

type IdempotencyAcquireResult struct {
	Outcome     IdempotencyOutcome
	Fence       int64
	StatusCode  int
	Headers     map[string]string
	Body        []byte
	OperationID string
}

type PendingConfirmationPayload struct {
	Status      string `json:"status"`
	OperationID string `json:"operationId,omitempty"`
}
