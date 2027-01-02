/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD REGION SERVICE

 1. Role:
    - Resolves the tenant's cloud credential and asks the provider for its regions; no static fallback.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	spanSvcListRegions       = "self_service.service.list_regions"
	spanSvcResolveGCPAccess  = "self_service.gcp_credentials.resolve_for_regions"
	awsAccountMissingMessage = "no AWS account is connected: add an AWS cloud connection and pass its connectionId"
	gcpAccountMissingMessage = "no GCP account is connected: save the GCP connection or pass a GCP cloud connectionId"
)

type CloudRegionSources struct {
	Regions        ports.CloudRegionPort
	Connections    ports.CloudAccessPort
	GCPConnections ports.GCPConnectionPort
	GCPCredentials ports.GCPCredentialPort
}

func (s *CloudDiscoveryService) SetRegionSources(src CloudRegionSources) {
	s.regions = src
}

func (s *CloudDiscoveryService) ListRegions(ctx context.Context, tenantID, provider, connectionID string) ([]contracts.CloudRegion, error) {
	return instrument.SpanResult(ctx, spanSvcListRegions, func(ctx context.Context) ([]contracts.CloudRegion, error) {
		access, err := s.cloudAccess(ctx, tenantID, provider, connectionID)
		if err != nil {
			return nil, err
		}
		if s.regions.Regions == nil {
			return nil, sharederrors.NewDownstreamUnavailableError("cloud region discovery is not configured")
		}
		out, err := s.regions.Regions.ListRegions(ctx, access)
		return out, mapSSPServiceErr(err)
	})
}

func (s *CloudDiscoveryService) cloudAccess(ctx context.Context, tenantID, provider, connectionID string) (contracts.CloudAccess, error) {
	if connectionID == "" {
		if provider == "GCP" {
			return s.savedGCPAccess(ctx, tenantID)
		}
		return contracts.CloudAccess{}, sharederrors.NewDownstreamUnavailableError(awsAccountMissingMessage)
	}
	if s.regions.Connections == nil {
		return contracts.CloudAccess{}, sharederrors.NewDownstreamUnavailableError("cloud connections are not available")
	}
	access, err := s.regions.Connections.CloudAccess(ctx, tenantID, connectionID)
	if err != nil {
		return contracts.CloudAccess{}, mapSSPServiceErr(err)
	}
	if access.Provider != provider {
		return contracts.CloudAccess{}, sharederrors.NewValidationError("connectionId is not a " + provider + " connection").At("connectionId")
	}
	return access, nil
}

func (s *CloudDiscoveryService) savedGCPAccess(ctx context.Context, tenantID string) (contracts.CloudAccess, error) {
	none := contracts.CloudAccess{}
	if s.regions.GCPConnections == nil || s.regions.GCPCredentials == nil {
		return none, sharederrors.NewDownstreamUnavailableError(gcpAccountMissingMessage)
	}
	conn, err := s.regions.GCPConnections.GetConnection(ctx, tenantID)
	if sharederrors.IsNotFoundError(err) {
		return none, contracts.WithCause(sharederrors.NewDownstreamUnavailableError(gcpAccountMissingMessage), err)
	}
	if err != nil {
		return none, err
	}
	token, err := instrument.ClientSpanResult(ctx, spanSvcResolveGCPAccess, func(ctx context.Context) (string, error) {
		value, resolveErr := s.regions.GCPCredentials.Resolve(ctx, tenantID, conn.CredentialRef)
		return value, instrument.FromExternal(resolveErr)
	})
	if err != nil || token == "" {
		return none, contracts.WithCause(sharederrors.NewDownstreamUnavailableError("gcp credential could not be resolved"), err)
	}
	return contracts.CloudAccess{Provider: "GCP", ProjectID: conn.ProjectID, Token: token}, nil
}
