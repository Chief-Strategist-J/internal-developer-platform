/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY TO CLOUD CONNECTION BRIDGE (X-03)

  - Field mapping only; the provider is read when called, because it is built after observability.
*/
package bridges

import (
	"context"

	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type observabilityCloudSessions struct {
	provider func() *infrastructureascode.InfrastructureAsCodeModule
}

func NewObservabilityCloudSessionBridge(provider func() *infrastructureascode.InfrastructureAsCodeModule) centralizedobservability.CloudSessionBridge {
	return observabilityCloudSessions{provider: provider}
}

func (b observabilityCloudSessions) CloudCredential(ctx context.Context, tenantID, connectionID string) (centralizedobservability.CloudCredential, error) {
	module := b.provider()
	if module == nil {
		return centralizedobservability.CloudCredential{}, sharedErrors.NewDownstreamUnavailableError("cloud connections are not available")
	}
	s, err := module.CloudSession(ctx, tenantID, connectionID)
	if err != nil {
		return centralizedobservability.CloudCredential{}, err
	}
	return centralizedobservability.CloudCredential{
		Provider: s.Provider, ProjectID: s.ProjectID, Token: s.SessionToken,
		AccessKey: s.AccessKeyID, SecretKey: s.SecretAccessKey,
	}, nil
}
