/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES SETTINGS PORTS

  - Policy settings storage and the audit record every change needs.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

type PolicyStorePort interface {
	PolicySettings(ctx context.Context, tenantID string) (contracts.PolicySettingsView, error)
	SavePolicySettings(ctx context.Context, tenantID string, in contracts.PolicySettings, version int64) (int64, error)
}

type PolicyAuditPort interface {
	Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error
}
