/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING TENANT GKE CLUSTER ADAPTER (V.3 role 11, G-07)

 1. Role:
    - Creates clusters with the GKE API using the calling tenant's saved GCP connection and credential, resolved at call time.
 2. Invariants:
    - No saved connection or unresolved credential answers a typed unavailable error (503); nothing is provisioned and nothing is faked.
    - The credential lives only for the duration of one call.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	gcpConnectionMissingMessage = "gcp connection is not configured for this tenant"
	gcpCredentialMissingMessage = "gcp credential could not be resolved"
	spanCredentialResolve       = "self_service.adapter.gcp_credentials.resolve"
)

type TenantGKEClusterAdapter struct {
	connections ports.GCPConnectionPort
	credentials ports.GCPCredentialPort
	resilience  resilience.ResilienceConfig
	allowedURLs []string
}

func NewTenantGKEClusterAdapter(connections ports.GCPConnectionPort, credentials ports.GCPCredentialPort, resCfg resilience.ResilienceConfig, allowedURLs []string) *TenantGKEClusterAdapter {
	return &TenantGKEClusterAdapter{connections: connections, credentials: credentials, resilience: resCfg, allowedURLs: allowedURLs}
}

func (a *TenantGKEClusterAdapter) ProvisionCluster(ctx context.Context, spec contracts.ClusterSpec) (*contracts.ClusterRecord, error) {
	sc, err := db.ScopeFromContext(ctx)
	if err != nil || sc.TenantID == "" {
		return nil, contracts.WithCause(sharedErrors.NewUnauthorizedError("tenant scope is required"), instrument.FromExternal(err))
	}
	conn, err := a.connections.GetConnection(ctx, sc.TenantID)
	if err != nil {
		if sharedErrors.IsNotFoundError(err) {
			return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError(gcpConnectionMissingMessage), err)
		}
		return nil, err
	}
	token, err := instrument.ClientSpanResult(ctx, spanCredentialResolve, func(ctx context.Context) (string, error) {
		value, resolveErr := a.credentials.Resolve(ctx, sc.TenantID, conn.CredentialRef)
		return value, instrument.FromExternal(resolveErr)
	})
	if err != nil || token == "" {
		return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError(gcpCredentialMissingMessage), err)
	}
	client := cluster.NewGKEClusterClient(cluster.GKEConfig{
		BaseURL: conn.APIBaseURL, AllowedBaseURLs: a.allowedURLs, Token: token, ProjectID: conn.ProjectID,
		PollInterval:     time.Duration(conn.PollIntervalSeconds) * time.Second,
		OperationTimeout: time.Duration(conn.OperationTimeoutSeconds) * time.Second,
	}, a.resilience)
	return NewGKEClusterClientAdapter(client).ProvisionCluster(ctx, spec)
}
