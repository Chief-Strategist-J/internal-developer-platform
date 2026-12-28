/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS PORTS (V.3 role 10)

 1. Role:
    - Persistence of allowed hosts, token-to-origin bindings, the cross-tenant approval queue and token usage.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type ConnectorAccessPort interface {
	ListPendingApprovals(ctx context.Context, lastID string, limit int) ([]contracts.CloudConnection, error)
	ListAllowedHosts(ctx context.Context, tenantID string) ([]contracts.AllowedHost, error)
	AddAllowedHost(ctx context.Context, tenantID string, host contracts.AllowedHost, evt ProgramOutboxEvent) error
	DeleteAllowedHost(ctx context.Context, tenantID, host string, evt ProgramOutboxEvent) error
	BindTokenOrigin(ctx context.Context, tenantID, reference, origin string) (string, error)
	TokenInUse(ctx context.Context, tenantID, reference, exceptConnectionID string) (bool, error)
}
