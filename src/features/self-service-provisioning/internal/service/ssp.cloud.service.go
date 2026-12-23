/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY & OPERATION SERVICE (SSP-10..12)

 1. Role:
    - Orchestrates cloud resource catalog reads, history/relationships/tags/metrics/terraform inspection,
    async operation submission (refresh, start/stop, cluster reconnect), and cluster infra registration.
 2. Invariants:
    - Zero goroutines, zero direct time.Now calls (clock and IDs injected).
    - Every function <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package service

import (
	"context"
	stderrors "errors"
	"strings"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type CloudDiscoveryConfigValues struct {
	AWSRegions         []string
	GCPRegions         []string
	OperationPathPrefx string
}

type CloudDiscoveryService struct {
	repo     ports.CloudDiscoveryRepositoryPort
	provider ports.CloudProviderDiscoveryPort
	cfg      CloudDiscoveryConfigValues
	now      func() time.Time
	newID    func(prefix string) string
}

func NewCloudDiscoveryService(repo ports.CloudDiscoveryRepositoryPort, prov ports.CloudProviderDiscoveryPort, cfg CloudDiscoveryConfigValues, now func() time.Time, newID func(string) string) *CloudDiscoveryService {
	return &CloudDiscoveryService{repo: repo, provider: prov, cfg: cfg, now: now, newID: newID}
}

func (s *CloudDiscoveryService) ListCloudResources(ctx context.Context, tenantID string, f contracts.CloudResourceFilter) ([]contracts.CloudResource, error) {
	if err := rules.ValidateCloudProviderFilter(f.Provider); err != nil {
		return nil, err
	}
	res, err := s.repo.ListCloudResources(ctx, tenantID, f)
	return res, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) GetCloudResource(ctx context.Context, tenantID, id string) (contracts.CloudResource, error) {
	if err := rules.ValidateCloudID(id, "id"); err != nil {
		return contracts.CloudResource{}, err
	}
	res, _, _, err := s.repo.GetCloudResource(ctx, tenantID, id)
	return res, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) DeleteCloudResource(ctx context.Context, tenantID, id string) error {
	if err := rules.ValidateCloudID(id, "id"); err != nil {
		return err
	}
	return mapSSPServiceErr(s.repo.MarkCloudResourceDeleted(ctx, tenantID, id))
}

func (s *CloudDiscoveryService) ListRelationships(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceRelationship, error) {
	if err := rules.ValidateCloudID(resourceID, "resourceId"); err != nil {
		return nil, err
	}
	_, rels, _, err := s.repo.GetCloudResource(ctx, tenantID, resourceID)
	if err != nil {
		return nil, mapSSPServiceErr(err)
	}
	if rels == nil {
		return []contracts.ResourceRelationship{}, nil
	}
	return rels, nil
}

func (s *CloudDiscoveryService) ListHistory(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceHistoryEntry, error) {
	if err := rules.ValidateCloudID(resourceID, "resourceId"); err != nil {
		return nil, err
	}
	if _, _, _, err := s.repo.GetCloudResource(ctx, tenantID, resourceID); err != nil {
		return nil, mapSSPServiceErr(err)
	}
	out, err := s.repo.ListCloudResourceHistory(ctx, tenantID, resourceID)
	return out, mapSSPPortErrNonNil(err)
}

func (s *CloudDiscoveryService) GetTags(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTags, error) {
	res, err := s.GetCloudResource(ctx, tenantID, resourceID)
	if err != nil {
		return contracts.ResourceTags{}, err
	}
	tags := res.Tags
	if tags == nil {
		tags = []contracts.CloudTag{}
	}
	return contracts.ResourceTags{TenantID: tenantID, ResourceID: resourceID, Tags: tags}, nil
}

func (s *CloudDiscoveryService) GetMetrics(ctx context.Context, tenantID, resourceID, windowRaw string) (contracts.ResourceMetrics, error) {
	win, err := rules.ValidateMetricsWindow(windowRaw)
	if err != nil {
		return contracts.ResourceMetrics{}, err
	}
	res, gErr := s.GetCloudResource(ctx, tenantID, resourceID)
	if gErr != nil {
		return contracts.ResourceMetrics{}, gErr
	}
	series, mErr := s.provider.FetchProviderMetrics(ctx, res.Provider, res.ProviderResourceID, win)
	if mErr != nil {
		return contracts.ResourceMetrics{}, mapSSPServiceErr(mErr)
	}
	return contracts.ResourceMetrics{TenantID: tenantID, ResourceID: resourceID, Window: win, Series: series, CollectedAt: s.now().UTC().Format(time.RFC3339)}, nil
}

func (s *CloudDiscoveryService) GetTerraformLink(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTerraformLink, error) {
	if err := rules.ValidateCloudID(resourceID, "resourceId"); err != nil {
		return contracts.ResourceTerraformLink{}, err
	}
	_, _, tfLink, err := s.repo.GetCloudResource(ctx, tenantID, resourceID)
	return tfLink, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) RefreshResource(ctx context.Context, tenantID, actorID, resourceID string) (contracts.CloudOperation, error) {
	res, err := s.GetCloudResource(ctx, tenantID, resourceID)
	if err != nil {
		return contracts.CloudOperation{}, err
	}
	return s.submitOperation(ctx, contracts.CloudOperation{TenantID: tenantID, Kind: "RESOURCE_REFRESH", ResourceID: resourceID, Provider: res.Provider, RequestedBy: actorID}, contracts.ProviderActionInput{
		Provider: res.Provider, Kind: "RESOURCE_REFRESH", ResourceID: resourceID, ConnectionID: res.ConnectionID, Location: res.Region,
	})
}

func (s *CloudDiscoveryService) GetOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error) {
	if err := rules.ValidateCloudID(operationID, "operationId"); err != nil {
		return contracts.CloudOperation{}, err
	}
	op, err := s.repo.GetCloudOperation(ctx, tenantID, operationID)
	return op, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) StartOrStopInstance(ctx context.Context, in contracts.InstanceActionInput) (contracts.CloudOperation, error) {
	if in.Provider == "AWS" {
		if err := rules.ValidateAwsInstanceAction(in.InstanceID, contracts.AwsInstanceActionRequest{ConnectionID: in.ConnectionID, Region: in.Location}); err != nil {
			return contracts.CloudOperation{}, err
		}
	} else {
		if err := rules.ValidateGcpInstanceAction(in.InstanceID, contracts.GcpInstanceActionRequest{ConnectionID: in.ConnectionID, Zone: in.Location}); err != nil {
			return contracts.CloudOperation{}, err
		}
	}
	return s.submitOperation(ctx, contracts.CloudOperation{TenantID: in.TenantID, Kind: in.Action, ResourceID: in.InstanceID, Provider: in.Provider, RequestedBy: in.ActorID}, contracts.ProviderActionInput{
		Provider: in.Provider, Kind: in.Action, ResourceID: in.InstanceID, ConnectionID: in.ConnectionID, Location: in.Location,
	})
}

func (s *CloudDiscoveryService) submitOperation(ctx context.Context, op contracts.CloudOperation, act contracts.ProviderActionInput) (contracts.CloudOperation, error) {
	if s.provider != nil {
		if err := s.provider.ExecuteProviderAction(ctx, act); err != nil {
			return contracts.CloudOperation{}, mapSSPServiceErr(err)
		}
	}
	op.OperationID = s.newID("cop_")
	op.Status = "PENDING"
	saved, err := s.repo.CreateCloudOperation(ctx, op)
	return saved, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) RegisterClusterFromInfra(ctx context.Context, tenantID, actorID string, req contracts.RegisterClusterFromInfrastructureRequest) (contracts.ClusterInfrastructureLink, error) {
	if err := rules.ValidateRegisterClusterFromInfra(req); err != nil {
		return contracts.ClusterInfrastructureLink{}, err
	}
	link := contracts.ClusterInfrastructureLink{
		TenantID: tenantID, ClusterID: s.newID("cls_"), InfrastructureProjectID: req.InfrastructureProjectID,
		Provider: req.Provider, ClusterResourceID: req.ClusterResourceID, ClusterName: strings.TrimSpace(req.ClusterName),
		ConnectionMode: req.ConnectionMode, ConnectionStatus: "PENDING", RegisteredBy: actorID,
	}
	saved, err := s.repo.UpsertClusterInfraLink(ctx, link, req.ConnectionMode)
	return saved, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) GetClusterInfra(ctx context.Context, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, error) {
	if err := rules.ValidateCloudID(clusterID, "clusterId"); err != nil {
		return contracts.ClusterInfrastructureLink{}, err
	}
	link, _, err := s.repo.GetClusterInfraLink(ctx, tenantID, clusterID)
	return link, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) ReconnectCluster(ctx context.Context, tenantID, actorID, clusterID string) (contracts.CloudOperation, error) {
	link, err := s.GetClusterInfra(ctx, tenantID, clusterID)
	if err != nil {
		return contracts.CloudOperation{}, err
	}
	if uErr := s.repo.UpdateClusterReconnect(ctx, tenantID, clusterID); uErr != nil {
		return contracts.CloudOperation{}, mapSSPServiceErr(uErr)
	}
	return s.submitOperation(ctx, contracts.CloudOperation{TenantID: tenantID, Kind: "CLUSTER_RECONNECT", ResourceID: clusterID, Provider: link.Provider, RequestedBy: actorID}, contracts.ProviderActionInput{
		Provider: link.Provider, Kind: "CLUSTER_RECONNECT", ResourceID: clusterID, ConnectionID: link.ClusterResourceID,
	})
}

func (s *CloudDiscoveryService) GetClusterConnectionStatus(ctx context.Context, tenantID, clusterID string) (contracts.ClusterConnectionStatus, error) {
	if err := rules.ValidateCloudID(clusterID, "clusterId"); err != nil {
		return contracts.ClusterConnectionStatus{}, err
	}
	_, st, err := s.repo.GetClusterInfraLink(ctx, tenantID, clusterID)
	return st, mapSSPServiceErr(err)
}

func mapSSPPortErrNonNil(err error) error {
	if err == nil {
		return nil
	}
	return mapSSPServiceErr(err)
}

func mapSSPServiceErr(err error) error {
	if err == nil {
		return nil
	}
	var appErr *sharederrors.ApplicationError
	if stderrors.As(err, &appErr) {
		return err
	}
	var portErr *kernel.PortError
	if !stderrors.As(err, &portErr) {
		return sharederrors.NewInternalError("self-service discovery failure", err)
	}
	switch portErr.Kind {
	case kernel.PortErrorNotFound:
		return sharederrors.NewNotFoundError(portErr.Message)
	case kernel.PortErrorConflict:
		return sharederrors.NewConflictError(portErr.Message)
	case kernel.PortErrorUnavailable:
		return sharederrors.NewDownstreamUnavailableError(portErr.Message)
	}
	return sharederrors.NewInternalError("self-service discovery failure", err)
}
