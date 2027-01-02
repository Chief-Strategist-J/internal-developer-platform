/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports IdentityModule, BuildModule, NewModule, ModuleDeps, and IdentityBridgeProvider.
    - Internal services, adapters, and ports remain unexposed outside this package.
 2. Invariants:
    - Zero inline comments below this header.
*/
package identityintegration

import (
	"context"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/ports"
)

type (
	OwnedAsset      = contracts.OwnedAsset
	OwnerTransfer   = contracts.OwnerTransfer
	OwnershipSource = ports.OwnershipPort
)

const (
	CategoryApplications  = contracts.CategoryApplications
	CategoryInfraProjects = contracts.CategoryInfraProjects
	CategorySLOs          = contracts.CategorySLOs
	CategoryTemplates     = contracts.CategoryTemplates
)

type CallerAuthCheckRequest struct {
	TenantID          string
	SessionID         string
	Environment       string
	ServiceName       string
	RepositoryID      string
	Ref               string
	AgentID           string
	DelegatingSubject string
}

type CallerAuthCheckResult struct {
	Allowed    bool
	DenyReason string
}

type WorkloadIdentityRequest struct {
	TenantID string
	AppName  string
	EnvUID   string
}

type WorkloadIdentityResult struct {
	Bound    bool
	K8sSA    string
	GCPSA    string
	SPIFFEID string
}

type IdentityBridgeProvider interface {
	VerifyCallerAuthorization(ctx context.Context, req CallerAuthCheckRequest) (CallerAuthCheckResult, error)
	ResolveWorkloadIdentity(ctx context.Context, req WorkloadIdentityRequest) (WorkloadIdentityResult, error)
}

type DownstreamRevocationGuard interface {
	RevokeSessionAndPAMGrants(ctx context.Context, tenantID, subjectID, sessionID, reason string) error
	RevokeSignedOutSessions(ctx context.Context, tenantID, subjectID string, sessionIDs []string, reason string) error
}

func NewModule(deps ModuleDeps) *IdentityModule {
	return BuildModule(deps)
}
