/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE TO CLOUD CONNECTION BRIDGE (X-03)

 1. Role:
    - Field mapping only; the provider is read when called, because it is built after self-service.
 2. Invariants:
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type selfServiceCloudSessions struct {
	provider func() *infrastructureascode.InfrastructureAsCodeModule
}

func NewSelfServiceCloudSessionBridge(provider func() *infrastructureascode.InfrastructureAsCodeModule) selfserviceprovisioning.CloudSessionBridge {
	return selfServiceCloudSessions{provider: provider}
}

func (b selfServiceCloudSessions) CloudAccess(ctx context.Context, tenantID, connectionID string) (selfserviceprovisioning.CloudAccess, error) {
	module := b.provider()
	if module == nil {
		return selfserviceprovisioning.CloudAccess{}, sharedErrors.NewDownstreamUnavailableError("cloud connections are not available")
	}
	s, err := module.CloudSession(ctx, tenantID, connectionID)
	if err != nil {
		return selfserviceprovisioning.CloudAccess{}, err
	}
	return selfserviceprovisioning.CloudAccess{
		Provider: s.Provider, ProjectID: s.ProjectID, Region: s.DefaultRegion, Token: s.SessionToken,
		AccessKeyID: s.AccessKeyID, SecretAccessKey: s.SecretAccessKey,
	}, nil
}
