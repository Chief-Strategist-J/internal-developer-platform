/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT DATABASE PROVISIONER PORT (V.3 role 10, Phase 1)

 1. Role:
    - Creates, extends and revokes ephemeral accounts on a target database named by a connection secret.
 2. Invariants:
    - Revoke is idempotent: a missing account is success. Errors never carry the connection string or password.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

type DatabaseAccount struct {
	Username   string
	Password   contracts.SecretValue
	ValidUntil contracts.Instant
	GrantRoles []string
}

type DatabaseProvisioner interface {
	Target(dsn contracts.SecretValue) (contracts.DatabaseTarget, error)
	Create(ctx context.Context, dsn contracts.SecretValue, account DatabaseAccount) error
	Extend(ctx context.Context, dsn contracts.SecretValue, username string, validUntil contracts.Instant) error
	Revoke(ctx context.Context, dsn contracts.SecretValue, username string) error
}
