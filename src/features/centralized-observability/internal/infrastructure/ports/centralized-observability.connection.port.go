package ports

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

// GuardedClient lets the service hold the guarded client without importing a transport package.
type GuardedClient = *http.Client

type ConnectionResolver interface {
	// Resolve returns the tenant's saved connection for source; an application error with rule SOURCE_NOT_CONFIGURED when none is saved.
	Resolve(ctx context.Context, tenantID, source string) (contracts.SourceEndpoint, error)
	// Client returns the guarded HTTP client that every call to a user-supplied address must use.
	Client() *http.Client
}
