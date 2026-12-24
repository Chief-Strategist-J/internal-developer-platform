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

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	spanSvcListCloudResources         = "self_service.service.list_cloud_resources"
	spanSvcGetCloudResource           = "self_service.service.get_cloud_resource"
	spanSvcDeleteCloudResource        = "self_service.service.delete_cloud_resource"
	spanSvcListRelationships          = "self_service.service.list_relationships"
	spanSvcListHistory                = "self_service.service.list_history"
	spanSvcGetTags                    = "self_service.service.get_tags"
	spanSvcGetMetrics                 = "self_service.service.get_metrics"
	spanSvcGetTerraformLink           = "self_service.service.get_terraform_link"
	spanSvcRefreshResource            = "self_service.service.refresh_resource"
	spanSvcGetOperation               = "self_service.service.get_operation"
	spanSvcStartOrStopInstance        = "self_service.service.start_or_stop_instance"
	spanSvcRegisterClusterFromInfra   = "self_service.service.register_cluster_from_infra"
	spanSvcGetClusterInfra            = "self_service.service.get_cluster_infra"
	spanSvcReconnectCluster           = "self_service.service.reconnect_cluster"
	spanSvcGetClusterConnectionStatus = "self_service.service.get_cluster_connection_status"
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
	return instrument.SpanResult(ctx, spanSvcListCloudResources, func(ctx context.Context) ([]contracts.CloudResource, error) {
		return s.listCloudResources(ctx, tenantID, f)
	})
}

func (s *CloudDiscoveryService) listCloudResources(ctx context.Context, tenantID string, f contracts.CloudResourceFilter) ([]contracts.CloudResource, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_provider_filter", func() error { return rules.ValidateCloudProviderFilter(f.Provider) }); err != nil {
		return nil, err
	}
	res, err := s.repo.ListCloudResources(ctx, tenantID, f)
	return res, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) GetCloudResource(ctx context.Context, tenantID, id string) (contracts.CloudResource, error) {
	return instrument.SpanResult(ctx, spanSvcGetCloudResource, func(ctx context.Context) (contracts.CloudResource, error) {
		return s.getCloudResource(ctx, tenantID, id)
	})
}

func (s *CloudDiscoveryService) getCloudResource(ctx context.Context, tenantID, id string) (contracts.CloudResource, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(id, "id") }); err != nil {
		return contracts.CloudResource{}, err
	}
	res, _, _, err := s.repo.GetCloudResource(ctx, tenantID, id)
	return res, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) DeleteCloudResource(ctx context.Context, tenantID, id string, version int64) error {
	return instrument.Span(ctx, spanSvcDeleteCloudResource, func(ctx context.Context) error {
		return s.deleteCloudResource(ctx, tenantID, id, version)
	})
}

func (s *CloudDiscoveryService) deleteCloudResource(ctx context.Context, tenantID, id string, version int64) error {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(id, "id") }); err != nil {
		return err
	}
	current, err := s.GetCloudResource(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if current.Version != version {
		return sharederrors.NewPreconditionFailedError("If-Match does not match the current version")
	}
	return mapSSPServiceErr(s.repo.MarkCloudResourceDeleted(ctx, tenantID, id, version))
}

func (s *CloudDiscoveryService) ListRelationships(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceRelationship, error) {
	return instrument.SpanResult(ctx, spanSvcListRelationships, func(ctx context.Context) ([]contracts.ResourceRelationship, error) {
		return s.listRelationships(ctx, tenantID, resourceID)
	})
}

func (s *CloudDiscoveryService) listRelationships(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceRelationship, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(resourceID, "resourceId") }); err != nil {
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
	return instrument.SpanResult(ctx, spanSvcListHistory, func(ctx context.Context) ([]contracts.ResourceHistoryEntry, error) {
		return s.listHistory(ctx, tenantID, resourceID)
	})
}

func (s *CloudDiscoveryService) listHistory(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceHistoryEntry, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(resourceID, "resourceId") }); err != nil {
		return nil, err
	}
	if _, _, _, err := s.repo.GetCloudResource(ctx, tenantID, resourceID); err != nil {
		return nil, mapSSPServiceErr(err)
	}
	out, err := s.repo.ListCloudResourceHistory(ctx, tenantID, resourceID)
	return out, mapSSPPortErrNonNil(err)
}

func (s *CloudDiscoveryService) GetTags(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTags, error) {
	return instrument.SpanResult(ctx, spanSvcGetTags, func(ctx context.Context) (contracts.ResourceTags, error) {
		return s.getTags(ctx, tenantID, resourceID)
	})
}

func (s *CloudDiscoveryService) getTags(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTags, error) {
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
	return instrument.SpanResult(ctx, spanSvcGetMetrics, func(ctx context.Context) (contracts.ResourceMetrics, error) {
		return s.getMetrics(ctx, tenantID, resourceID, windowRaw)
	})
}

func (s *CloudDiscoveryService) getMetrics(ctx context.Context, tenantID, resourceID, windowRaw string) (contracts.ResourceMetrics, error) {
	var win string
	err := ruleSpan(ctx, "self_service.rules.metrics_window", func() (ruleErr error) {
		win, ruleErr = rules.ValidateMetricsWindow(windowRaw)
		return ruleErr
	})
	if err != nil {
		return contracts.ResourceMetrics{}, err
	}
	res, gErr := s.GetCloudResource(ctx, tenantID, resourceID)
	if gErr != nil {
		return contracts.ResourceMetrics{}, gErr
	}
	series, mErr := s.provider.FetchProviderMetrics(ctx, res.Provider, res.ProviderResourceID, win)
	if mErr != nil {
		var portErr *kernel.PortError
		if !stderrors.As(mErr, &portErr) || portErr.Kind != kernel.PortErrorRejected {
			return contracts.ResourceMetrics{}, mapSSPServiceErr(mErr)
		}
		recordRecovered(ctx, "empty_metrics", mErr)
		series = []contracts.ResourceMetricSeries{}
	}
	if series == nil {
		series = []contracts.ResourceMetricSeries{}
	}
	return contracts.ResourceMetrics{TenantID: tenantID, ResourceID: resourceID, Window: win, Series: series, CollectedAt: s.now().UTC().Format(time.RFC3339)}, nil
}

func (s *CloudDiscoveryService) GetTerraformLink(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTerraformLink, error) {
	return instrument.SpanResult(ctx, spanSvcGetTerraformLink, func(ctx context.Context) (contracts.ResourceTerraformLink, error) {
		return s.getTerraformLink(ctx, tenantID, resourceID)
	})
}

func (s *CloudDiscoveryService) getTerraformLink(ctx context.Context, tenantID, resourceID string) (contracts.ResourceTerraformLink, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(resourceID, "resourceId") }); err != nil {
		return contracts.ResourceTerraformLink{}, err
	}
	_, _, tfLink, err := s.repo.GetCloudResource(ctx, tenantID, resourceID)
	return tfLink, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) RefreshResource(ctx context.Context, tenantID, actorID, resourceID string) (contracts.CloudOperation, error) {
	return instrument.SpanResult(ctx, spanSvcRefreshResource, func(ctx context.Context) (contracts.CloudOperation, error) {
		return s.refreshResource(ctx, tenantID, actorID, resourceID)
	})
}

func (s *CloudDiscoveryService) refreshResource(ctx context.Context, tenantID, actorID, resourceID string) (contracts.CloudOperation, error) {
	res, err := s.GetCloudResource(ctx, tenantID, resourceID)
	if err != nil {
		return contracts.CloudOperation{}, err
	}
	return s.submitOperation(ctx, contracts.CloudOperation{TenantID: tenantID, Kind: "RESOURCE_REFRESH", ResourceID: resourceID, Provider: res.Provider, RequestedBy: actorID}, contracts.ProviderActionInput{
		Provider: res.Provider, Kind: "RESOURCE_REFRESH", ResourceID: resourceID, ConnectionID: res.ConnectionID, Location: res.Region,
	})
}

func (s *CloudDiscoveryService) GetOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error) {
	return instrument.SpanResult(ctx, spanSvcGetOperation, func(ctx context.Context) (contracts.CloudOperation, error) {
		return s.getOperation(ctx, tenantID, operationID)
	})
}

func (s *CloudDiscoveryService) getOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(operationID, "operationId") }); err != nil {
		return contracts.CloudOperation{}, err
	}
	op, err := s.repo.GetCloudOperation(ctx, tenantID, operationID)
	return op, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) StartOrStopInstance(ctx context.Context, in contracts.InstanceActionInput) (contracts.CloudOperation, error) {
	return instrument.SpanResult(ctx, spanSvcStartOrStopInstance, func(ctx context.Context) (contracts.CloudOperation, error) {
		return s.startOrStopInstance(ctx, in)
	})
}

func (s *CloudDiscoveryService) startOrStopInstance(ctx context.Context, in contracts.InstanceActionInput) (contracts.CloudOperation, error) {
	if in.Provider == "AWS" {
		if err := ruleSpan(ctx, "self_service.rules.aws_instance_action", func() error {
			return rules.ValidateAwsInstanceAction(in.InstanceID, contracts.AwsInstanceActionRequest{ConnectionID: in.ConnectionID, Region: in.Location})
		}); err != nil {
			return contracts.CloudOperation{}, err
		}
	} else {
		if err := ruleSpan(ctx, "self_service.rules.gcp_instance_action", func() error {
			return rules.ValidateGcpInstanceAction(in.InstanceID, contracts.GcpInstanceActionRequest{ConnectionID: in.ConnectionID, Zone: in.Location})
		}); err != nil {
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
	return instrument.SpanResult(ctx, spanSvcRegisterClusterFromInfra, func(ctx context.Context) (contracts.ClusterInfrastructureLink, error) {
		return s.registerClusterFromInfra(ctx, tenantID, actorID, req)
	})
}

func (s *CloudDiscoveryService) registerClusterFromInfra(ctx context.Context, tenantID, actorID string, req contracts.RegisterClusterFromInfrastructureRequest) (contracts.ClusterInfrastructureLink, error) {
	if err := ruleSpan(ctx, "self_service.rules.register_cluster_from_infra", func() error { return rules.ValidateRegisterClusterFromInfra(req) }); err != nil {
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
	return instrument.SpanResult(ctx, spanSvcGetClusterInfra, func(ctx context.Context) (contracts.ClusterInfrastructureLink, error) {
		return s.getClusterInfra(ctx, tenantID, clusterID)
	})
}

func (s *CloudDiscoveryService) getClusterInfra(ctx context.Context, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(clusterID, "clusterId") }); err != nil {
		return contracts.ClusterInfrastructureLink{}, err
	}
	link, _, err := s.repo.GetClusterInfraLink(ctx, tenantID, clusterID)
	return link, mapSSPServiceErr(err)
}

func (s *CloudDiscoveryService) ReconnectCluster(ctx context.Context, tenantID, actorID, clusterID string) (contracts.CloudOperation, error) {
	return instrument.SpanResult(ctx, spanSvcReconnectCluster, func(ctx context.Context) (contracts.CloudOperation, error) {
		return s.reconnectCluster(ctx, tenantID, actorID, clusterID)
	})
}

func (s *CloudDiscoveryService) reconnectCluster(ctx context.Context, tenantID, actorID, clusterID string) (contracts.CloudOperation, error) {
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
	return instrument.SpanResult(ctx, spanSvcGetClusterConnectionStatus, func(ctx context.Context) (contracts.ClusterConnectionStatus, error) {
		return s.getClusterConnectionStatus(ctx, tenantID, clusterID)
	})
}

func (s *CloudDiscoveryService) getClusterConnectionStatus(ctx context.Context, tenantID, clusterID string) (contracts.ClusterConnectionStatus, error) {
	if err := ruleSpan(ctx, "self_service.rules.cloud_i_d", func() error { return rules.ValidateCloudID(clusterID, "clusterId") }); err != nil {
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
		return contracts.WithCause(sharederrors.NewInternalError("self-service discovery failure", err), err)
	}
	switch portErr.Kind {
	case kernel.PortErrorNotFound:
		return contracts.WithCause(sharederrors.NewNotFoundError(portErr.Message), err)
	case kernel.PortErrorConflict:
		return contracts.WithCause(sharederrors.NewConflictError(portErr.Message), err)
	case kernel.PortErrorUnavailable:
		return contracts.WithCause(sharederrors.NewDownstreamUnavailableError(portErr.Message), err)
	}
	return contracts.WithCause(sharederrors.NewInternalError("self-service discovery failure", err), err)
}

func ruleSpan(ctx context.Context, name string, fn func() error) error {
	if instrument.ActiveDepth(ctx) < instrument.D3 {
		return fn()
	}
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		err := fn()
		instrument.AddEvent(ctx, "rule.decision", attribute.String("rule.id", name), attribute.Bool("rule.allowed", err == nil))
		return err
	})
}

func recordRecovered(ctx context.Context, recovery string, err error) {
	instrument.AddEvent(ctx, "error.recovered", attribute.String("recovery.kind", recovery))
	instrument.Log(ctx, observability.LogLevelWarn, "self-service recovered from a failure",
		observability.String("recovery.kind", recovery), observability.String("error", err.Error()))
}
