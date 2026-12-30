/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing APPLICATION ROUTE PUBLIC SURFACE (V.3 role 13, X-05)

  - Publishes a deployed application route for another feature, authored by the authenticated principal.
*/
package routing

import (
	"context"
	"encoding/json"
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/features/routing/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type AppRoute = service.AppRoute

type AppGateway struct {
	ClusterID   string
	Environment string
	Namespace   string
	Name        string
	Host        string
	Port        int
	Protocol    string
}

func (m *RoutingModule) appResource(ctx context.Context, query ports.ResourceQuery, namespace, name string) (contracts.Resource, error) {
	all, err := m.service.List(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		if head := r.Base(); head.Namespace == namespace && head.Name == name && head.State == contracts.StateActive {
			return r, nil
		}
	}
	return nil, nil
}

// A stored gateway whose last change never reached Git is written again; one still on its way is reported.
func (m *RoutingModule) pendingChange(ctx context.Context, scope contracts.Scope, current contracts.Resource) (string, error) {
	changes, err := m.service.Changes(ctx, scope, ports.ChangeFilter{ResourceID: current.Base().ID})
	if err != nil || len(changes) == 0 || changes[0].State == contracts.ChangeStateSucceeded {
		return "", err
	}
	if !rules.ChangeNeverApplied(changes[0].State) {
		return changes[0].ID, nil
	}
	accepted, err := m.service.Mutate(ctx, scope, current, func(contracts.Resource) error { return nil })
	return accepted.ChangeID, err
}

// ApplyApproved starts a change that needs no approval; one awaiting approval or already applying is left alone.
func (m *RoutingModule) ApplyApproved(ctx context.Context, tenantID, actorID, changeID string) error {
	scope := contracts.Scope{TenantID: tenantID, ActorID: actorID}
	change, err := m.service.Change(ctx, scope, changeID)
	if err != nil || change.State != contracts.ChangeStateApproved {
		return err
	}
	_, err = m.service.Apply(ctx, scope, change, change.PlanHash)
	return err
}

func gatewayServes(gateway *contracts.Gateway, host string) bool {
	return slices.ContainsFunc(gateway.Servers, func(s contracts.GatewayServer) bool { return slices.Contains(s.Hosts, host) })
}

func (m *RoutingModule) EnsureAppGateway(ctx context.Context, tenantID, actorID string, in AppGateway) (string, string, error) {
	scope := contracts.Scope{TenantID: tenantID, ActorID: actorID}
	found, err := m.appResource(ctx, ports.ResourceQuery{TenantID: scope.TenantID, ClusterID: in.ClusterID, Kind: contracts.ResourceKindGateway}, in.Namespace, in.Name)
	if err != nil {
		return "", "", err
	}
	if found != nil {
		if !gatewayServes(found.(*contracts.Gateway), in.Host) {
			return "", "", sharedErrors.NewConflictError("gateway " + in.Name + " does not serve " + in.Host + "; edit it in the mesh page")
		}
		changeID, err := m.pendingChange(ctx, scope, found)
		return found.Base().ID, changeID, err
	}
	body, err := json.Marshal(contracts.Gateway{
		Head:    contracts.Head{Environment: in.Environment, Namespace: in.Namespace, Name: in.Name},
		Servers: []contracts.GatewayServer{{Port: in.Port, Protocol: in.Protocol, Hosts: []string{in.Host}}},
	})
	if err != nil {
		return "", "", err
	}
	accepted, err := m.service.Create(ctx, scope, contracts.ResourceKindGateway, in.ClusterID, body)
	return accepted.ResourceID, accepted.ChangeID, err
}

func (m *RoutingModule) RemoveAppRoute(ctx context.Context, tenantID, actorID string, in AppRoute) error {
	scope := contracts.Scope{TenantID: tenantID, ActorID: actorID}
	found, err := m.appResource(ctx, ports.ResourceQuery{TenantID: scope.TenantID, ClusterID: in.ClusterID, Kind: contracts.ResourceKindVirtualService}, in.Namespace, in.Service)
	if err != nil {
		return err
	}
	if virtual, ok := found.(*contracts.VirtualService); ok && slices.Equal(virtual.Hosts, []string{in.Hostname}) && rules.IsAppRoute(virtual.Routes, in.Service) {
		if _, err := m.service.Delete(ctx, scope, virtual); err != nil {
			return err
		}
	}
	return m.removeAppGateway(ctx, scope, in)
}

func (m *RoutingModule) removeAppGateway(ctx context.Context, scope contracts.Scope, in AppRoute) error {
	found, err := m.appResource(ctx, ports.ResourceQuery{TenantID: scope.TenantID, ClusterID: in.ClusterID, Kind: contracts.ResourceKindGateway}, in.Namespace, in.Service)
	if err != nil {
		return err
	}
	if gateway, ok := found.(*contracts.Gateway); ok && gatewayServes(gateway, in.Hostname) {
		if _, err = m.service.Delete(ctx, scope, gateway); sharedErrors.IsConflictError(err) {
			return nil
		}
	}
	return err
}

func (m *RoutingModule) PublishAppRoute(ctx context.Context, tenantID, actorID string, route AppRoute) (string, error) {
	return m.service.PublishAppRoute(ctx, contracts.Scope{TenantID: tenantID, ActorID: actorID}, route)
}
