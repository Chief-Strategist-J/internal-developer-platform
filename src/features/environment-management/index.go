/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports EnvironmentManagementModule, BuildModule, and ModuleDeps.
    - Internal services, adapters, and ports remain unexposed outside this package.
 2. Invariants:
    - Zero inline comments below this header.
*/
package environmentmanagement

import "context"

type EnvironmentBridgeProvider interface {
	CountTenantProjects(ctx context.Context, tenantID string) (int, error)
}

type TenantBillingBridge interface {
	ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error)
	UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error
}

type ArtifactAttestationBridge interface {
	VerifyArtifactForPromotion(ctx context.Context, tenantID, digest, targetClass string) (bool, string, error)
}

type AppEnvSecretsBridge interface {
	StoreSecretVar(ctx context.Context, tenantID, secretName, plaintext string) (string, error)
	RotateSecretVar(ctx context.Context, tenantID, secretRef, newPlaintext string) (string, error)
	RevokeSecretVar(ctx context.Context, tenantID, secretRef string) error
}

type EnvAppLookupBridge interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}

func NewModule(deps ModuleDeps) *EnvironmentManagementModule {
	return BuildModule(deps)
}
