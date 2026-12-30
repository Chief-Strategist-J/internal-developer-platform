/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing APPLICATION ROUTE PUBLICATION

  - One virtual service per deployed application service, written through the change flow.
  - An unchanged desired route writes nothing unless its last change never applied.
*/
package service

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type AppRoute struct {
	ClusterID   string
	Environment string
	Namespace   string
	Service     string
	Port        int
	Hostname    string
	GatewayID   string
	Path        string
}

func desiredRoute(in AppRoute) contracts.Route {
	route := contracts.Route{Destinations: []contracts.RouteDestination{{Host: in.Service, Port: in.Port, Weight: rules.FullWeight}}}
	if in.Path != "" {
		route.Matches = []contracts.RouteMatch{{Kind: rules.MatchURIPrefix, Value: in.Path}}
	}
	return route
}

func (s *RoutingService) PublishAppRoute(ctx context.Context, scope contracts.Scope, in AppRoute) (string, error) {
	gateway, err := s.Get(ctx, query(scope, "", contracts.ResourceKindGateway, in.GatewayID))
	if err != nil {
		return "", err
	}
	clusterID := gateway.Base().ClusterID
	if !rules.SameCluster(clusterID, in.ClusterID, s.settings.OwnClusterIDs) {
		return "", sharedErrors.NewConflictError("the gateway belongs to another cluster than the deployment")
	}
	all, err := s.List(ctx, query(scope, clusterID, contracts.ResourceKindVirtualService, ""))
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(all, func(r contracts.Resource) bool {
		return r.Base().Namespace == in.Namespace && r.Base().Name == in.Service && r.Base().State == contracts.StateActive
	})
	if at < 0 {
		return s.createAppRoute(ctx, scope, clusterID, in)
	}
	return s.updateAppRoute(ctx, scope, all[at].(*contracts.VirtualService), in)
}

func (s *RoutingService) createAppRoute(ctx context.Context, scope contracts.Scope, clusterID string, in AppRoute) (string, error) {
	body, err := json.Marshal(contracts.VirtualService{
		Head:  contracts.Head{Environment: in.Environment, Namespace: in.Namespace, Name: in.Service},
		Hosts: []string{in.Hostname}, GatewayIds: []string{in.GatewayID}, Routes: []contracts.Route{desiredRoute(in)},
	})
	if err != nil {
		return "", err
	}
	accepted, err := s.Create(ctx, scope, contracts.ResourceKindVirtualService, clusterID, body)
	return accepted.ChangeID, err
}

func (s *RoutingService) updateAppRoute(ctx context.Context, scope contracts.Scope, current *contracts.VirtualService, in AppRoute) (string, error) {
	if !rules.IsAppRoute(current.Routes, in.Service) {
		return "", sharedErrors.NewConflictError("virtual service " + current.Name + " has hand-made routes; edit it in the mesh page")
	}
	want := desiredRoute(in)
	same := slices.Equal(current.Hosts, []string{in.Hostname}) && slices.Equal(current.GatewayIds, []string{in.GatewayID}) &&
		len(current.Routes) == 1 && reflect.DeepEqual(current.Routes[0].Matches, want.Matches) && reflect.DeepEqual(current.Routes[0].Destinations, want.Destinations)
	if same {
		changes, err := s.ports.Repository.ListChanges(ctx, scope.TenantID, ports.ChangeFilter{ResourceID: current.ID})
		if err != nil {
			return "", err
		}
		if len(changes) > 0 && !rules.ChangeNeverApplied(changes[0].State) {
			if changes[0].State == contracts.ChangeStateSucceeded {
				return "", nil
			}
			return changes[0].ID, nil
		}
	}
	accepted, err := s.Mutate(ctx, scope, current, func(resource contracts.Resource) error {
		virtual := resource.(*contracts.VirtualService)
		virtual.Hosts, virtual.GatewayIds, virtual.Routes = []string{in.Hostname}, []string{in.GatewayID}, []contracts.Route{want}
		return nil
	})
	return accepted.ChangeID, err
}
