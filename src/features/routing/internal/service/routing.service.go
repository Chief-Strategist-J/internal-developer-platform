/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing SERVICE

  - Resource reads and writes; every write becomes a planned network change.
*/
package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const publicIDBytes = 13

var prefixes = map[string]string{
	contracts.ResourceKindGateway:          "mgw",
	contracts.ResourceKindVirtualService:   "vsvc",
	contracts.ResourceKindDestinationRule:  "drul",
	contracts.ResourceKindServiceEntry:     "sent",
	contracts.ResourceKindEgressGateway:    "egw",
	contracts.ResourceKindAppTrafficPolicy: "tpol",
}

type Settings struct {
	ApprovalEnvironments []string
	PlatformEnvironment  string
	IngressSelector      string
	OwnClusterIDs        []string
}

type Ports struct {
	Repository ports.RoutingRepositoryPort
	Manifests  ports.ManifestRepositoryPort
	Sync       ports.GitOpsSyncPort
	Runtime    ports.GatewayRuntimePort
	Clock      ports.ClockPort
	Mesh       ports.MeshServicePort
	Rollouts   ports.RolloutHostGuardPort
	Health     ports.TrafficHealthPort
	Apps       ports.AppDirectoryPort
}

type RoutingService struct {
	ports    Ports
	settings Settings
}

func NewRoutingService(p Ports, settings Settings) *RoutingService {
	return &RoutingService{ports: p, settings: settings}
}

func newID(prefix string) string { return prefix + "_" + ids.Hex(publicIDBytes) }

func query(scope contracts.Scope, clusterID, kind, id string) ports.ResourceQuery {
	return ports.ResourceQuery{TenantID: scope.TenantID, ClusterID: clusterID, Kind: kind, ID: id}
}

func (s *RoutingService) Get(ctx context.Context, q ports.ResourceQuery) (contracts.Resource, error) {
	resource, err := s.ports.Repository.Get(ctx, q)
	if err != nil {
		return nil, err
	}
	if resource.Base().State == contracts.StateDeleted {
		return nil, sharedErrors.NewNotFoundError("resource not found")
	}
	return resource, nil
}

func (s *RoutingService) List(ctx context.Context, q ports.ResourceQuery) ([]contracts.Resource, error) {
	return s.ports.Repository.List(ctx, q)
}

func (s *RoutingService) Create(ctx context.Context, scope contracts.Scope, kind, clusterID string, body []byte) (contracts.Accepted, error) {
	resource := contracts.NewResource(kind)
	if err := json.Unmarshal(body, resource); err != nil {
		return contracts.Accepted{}, sharedErrors.NewValidationError("invalid body")
	}
	head := resource.Base()
	head.ID, head.ClusterID, head.State, head.Version = newID(prefixes[kind]), clusterID, contracts.StateActive, 1
	return s.write(ctx, scope, plan{operation: contracts.OperationCreate, after: resource})
}

func (s *RoutingService) Mutate(ctx context.Context, scope contracts.Scope, current contracts.Resource, change func(contracts.Resource) error) (contracts.Accepted, error) {
	before, err := s.render(ctx, scope, current)
	if err != nil {
		return contracts.Accepted{}, err
	}
	if err := change(current); err != nil {
		return contracts.Accepted{}, err
	}
	current.Base().Version++
	return s.write(ctx, scope, plan{operation: contracts.OperationUpdate, before: before, after: current})
}

func (s *RoutingService) Delete(ctx context.Context, scope contracts.Scope, current contracts.Resource) (contracts.Accepted, error) {
	if err := s.guardUnused(ctx, scope, current); err != nil {
		return contracts.Accepted{}, err
	}
	before, err := s.render(ctx, scope, current)
	if err != nil {
		return contracts.Accepted{}, err
	}
	head := current.Base()
	head.State, head.Version = contracts.StateDeletePending, head.Version+1
	return s.write(ctx, scope, plan{operation: contracts.OperationDelete, before: before, after: current})
}

func (s *RoutingService) guardUnused(ctx context.Context, scope contracts.Scope, current contracts.Resource) error {
	if current.Kind() != contracts.ResourceKindGateway {
		return nil
	}
	used, err := s.GatewayRoutes(ctx, scope, current.Base())
	if err == nil && len(used) > 0 {
		return sharedErrors.NewConflictError("virtual services still use this gateway")
	}
	return err
}

func (s *RoutingService) GatewayRoutes(ctx context.Context, scope contracts.Scope, gateway *contracts.Head) ([]contracts.Resource, error) {
	all, err := s.List(ctx, query(scope, gateway.ClusterID, contracts.ResourceKindVirtualService, ""))
	return slices.DeleteFunc(all, func(r contracts.Resource) bool {
		return !slices.Contains(r.(*contracts.VirtualService).GatewayIds, gateway.ID)
	}), err
}

func (s *RoutingService) selectors(ctx context.Context, scope contracts.Scope, resource contracts.Resource) (rules.Selectors, error) {
	out := rules.Selectors{Ingress: s.settings.IngressSelector, GatewayNames: map[string]string{}}
	if resource.Kind() == contracts.ResourceKindEgressGateway {
		platform, err := s.ports.Repository.Platform(ctx)
		if err != nil {
			return out, err
		}
		if platform.EgressGatewaySelector == nil {
			return out, unset("egressGatewaySelector")
		}
		out.Egress = *platform.EgressGatewaySelector
	}
	virtual, ok := resource.(*contracts.VirtualService)
	if !ok {
		return out, nil
	}
	for _, id := range virtual.GatewayIds {
		gateway, err := s.Get(ctx, query(scope, virtual.ClusterID, contracts.ResourceKindGateway, id))
		if err != nil {
			return out, sharedErrors.NewRuleViolationError(contracts.RuleInvalid, "unknown gateway "+id)
		}
		out.GatewayNames[id] = gateway.Base().Namespace + "/" + gateway.Base().Name
	}
	return out, nil
}

func (s *RoutingService) render(ctx context.Context, scope contracts.Scope, resource contracts.Resource) (string, error) {
	selectors, err := s.selectors(ctx, scope, resource)
	if err != nil {
		return "", err
	}
	manifest, err := rules.Render(resource, selectors)
	return string(manifest), err
}

func assignIdentity(resource contracts.Resource) {
	switch r := resource.(type) {
	case *contracts.VirtualService:
		for i := range r.Routes {
			if r.Routes[i].ID == "" {
				r.Routes[i].ID = newID("rte")
			}
			r.Routes[i].Position = i
		}
	case *contracts.AppTrafficPolicy:
		r.Name = strings.ReplaceAll(r.ID, "_", "-")
	}
}
