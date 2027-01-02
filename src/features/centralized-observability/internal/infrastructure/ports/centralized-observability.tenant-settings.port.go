/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS STORE PORT

  - Saves return a precondition failure when the version moved.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type TenantSettingsStore interface {
	TelemetryAddresses(ctx context.Context, tenantID string) (contracts.TelemetryAddresses, error)
	SaveTelemetryAddresses(ctx context.Context, tenantID string, in contracts.TelemetryAddressesInput, version int64, audit contracts.AuditEntry) (int64, error)
	CheckDefaults(ctx context.Context, tenantID string) (contracts.CheckDefaults, error)
	SaveCheckDefaults(ctx context.Context, tenantID string, in contracts.CheckDefaultsInput, version int64, audit contracts.AuditEntry) (int64, error)
	// AllCheckDefaults lists tenants that set defaults, ordered by tenant after the given one; runs as the worker role.
	AllCheckDefaults(ctx context.Context, afterTenant string, limit int) ([]contracts.CheckDefaults, error)
}
