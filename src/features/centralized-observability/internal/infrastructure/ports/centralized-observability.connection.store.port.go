/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTION PORTS (V.3 role 10)

  - ConnectionRepository is tenant scoped; a stale version or a second live row for a source is a conflict.
  - ConnectionSecretStore keeps tokens encrypted outside this schema and speaks only basic types so a bridge can satisfy it.
  - ConnectionAuditor names the principal; a write that cannot be audited is not made.
  - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type ConnectionRepository interface {
	List(ctx context.Context, tenantID string) ([]contracts.ConnectionRecord, error)
	Find(ctx context.Context, tenantID, source string) (contracts.ConnectionRecord, bool, error)
	Insert(ctx context.Context, rec contracts.ConnectionRecord) error
	Update(ctx context.Context, rec contracts.ConnectionRecord) error
	Delete(ctx context.Context, tenantID, source string, version int64) (secretRef string, err error)
}

type ConnectionSecretStore interface {
	Store(ctx context.Context, tenantID, name, token string) (ref string, err error)
	Reveal(ctx context.Context, tenantID, ref string) (string, error)
	Revoke(ctx context.Context, tenantID, ref string) error
}

type ConnectionAuditor interface {
	Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error
}
