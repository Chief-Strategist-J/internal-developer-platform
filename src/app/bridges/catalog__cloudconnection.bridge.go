/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CATALOG TO CLOUD CONNECTION BRIDGE (X-03)

  - Field mapping only; the provider refuses connections that may not open a session.
*/
package bridges

import (
	"context"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
)

type catalogCloudCredentials struct {
	provider *infrastructureascode.InfrastructureAsCodeModule
}

func NewCatalogCloudCredentialBridge(provider *infrastructureascode.InfrastructureAsCodeModule) servicecatalog.CloudCredentialBridge {
	if provider == nil {
		return nil
	}
	return catalogCloudCredentials{provider: provider}
}

func (b catalogCloudCredentials) FederatedCredential(ctx context.Context, tenantID, connectionID string) (servicecatalog.CloudCredential, error) {
	s, err := b.provider.CloudSession(ctx, tenantID, connectionID)
	if err != nil {
		return servicecatalog.CloudCredential{}, err
	}
	return servicecatalog.CloudCredential{
		Provider: s.Provider, ProjectID: s.ProjectID, Token: s.SessionToken,
		AccessKey: s.AccessKeyID, SecretKey: s.SecretAccessKey,
	}, nil
}
