/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only the module, BuildModule, the Secrets capability, its value types and the EventPublisher it needs.
 2. Invariants:
    - Only src/app/ and src/main.go may import this root package (L-01, X-05).
    - Zero inline comments below this header.
*/
package secretsmanagement

import (
	"context"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
)

type (
	Config         = contracts.Config
	SecretValue    = contracts.SecretValue
	SecretRef      = contracts.SecretRef
	Secret         = contracts.Secret
	Subject        = contracts.Subject
	WriteCommand   = contracts.WriteCommand
	AccessCommand  = contracts.AccessCommand
	KeyCommand     = contracts.KeyCommand
	ListQuery      = contracts.ListQuery
	OutboxEvent    = contracts.OutboxEvent
	EventPublisher = ports.EventPublisher
)

func NewSecretValue(raw []byte) SecretValue { return contracts.NewSecretValue(raw) }

type Secrets interface {
	RegisterTenantKey(ctx context.Context, cmd KeyCommand) error
	CreateSecret(ctx context.Context, cmd WriteCommand) (Secret, error)
	PutVersion(ctx context.Context, cmd WriteCommand) (Secret, error)
	ReadSecret(ctx context.Context, cmd AccessCommand) (SecretValue, error)
	BindSubject(ctx context.Context, cmd AccessCommand) error
	RevokeSecret(ctx context.Context, ref SecretRef) error
	ListSecrets(ctx context.Context, q ListQuery) ([]Secret, error)
}
