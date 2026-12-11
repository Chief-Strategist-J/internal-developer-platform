/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT KEY WRAP PORT (V.3 role 10, P0-02)

 1. Role:
    - Seals and opens secret values with envelope encryption bound to tenant, path and version.
 2. Invariants:
    - The binding is mandatory; opening under a different binding fails closed.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

type Binding struct {
	TenantID string
	Path     string
	Version  int
}

type KeyWrap interface {
	Seal(ctx context.Context, keyURI string, value contracts.SecretValue, binding Binding) (contracts.Envelope, error)
	Open(ctx context.Context, envelope contracts.Envelope, binding Binding) (contracts.SecretValue, error)
}
