/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR TO DOMAINS AND ROUTING BRIDGE (X-03)

  - Runs as the deployment requester so each change keeps its author, Git commit and approval rule.
  - The deployed service's own address is applied at once when no approval is required and the
    requester also holds the apply permission; otherwise it waits for someone who does (fail closed).
*/
package bridges

import (
	"context"
	"strings"

	orchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/routing"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type orchestratorNetwork struct {
	catalog *servicecatalog.ServiceCatalogModule
	routes  *routing.RoutingModule
	access  authz.Authorizer
}

func NewOrchestratorNetworkBridge(catalog *servicecatalog.ServiceCatalogModule, routes *routing.RoutingModule, access authz.Authorizer) orchestrator.AppNetworkBridge {
	return orchestratorNetwork{catalog: catalog, routes: routes, access: access}
}

func (b orchestratorNetwork) asRequester(ctx context.Context, p orchestrator.ServicePublication) context.Context {
	return context.WithValue(ctx, middleware.SubjectContextKey, &authz.SubjectContext{ID: p.ActorID, TenantID: p.TenantID})
}

func (b orchestratorNetwork) mayApply(ctx context.Context, p orchestrator.ServicePublication) bool {
	caller := middleware.GetSubjectFromContext(ctx)
	if b.access == nil || caller == nil || caller.ID != p.ActorID || caller.TenantID != p.TenantID {
		return false
	}
	decision, err := b.access.Check(ctx, authz.CheckRequest{
		Principal: kernel.Principal{Subject: caller.ID, TenantID: caller.TenantID, Roles: caller.Roles},
		Resource:  string(authz.ResourceInfrastructure), Action: string(authz.ActionExecute), TenantID: p.TenantID,
	})
	return err == nil && (decision == authz.DecisionPermit || decision == authz.DecisionElevatedPermit)
}

func appRouteOf(p orchestrator.ServicePublication, gatewayID string) routing.AppRoute {
	return routing.AppRoute{
		Environment: p.Environment, ClusterID: p.ClusterID, Namespace: p.Namespace, Service: p.Service, Port: p.Port,
		Hostname: p.Hostname, GatewayID: gatewayID,
	}
}

func (b orchestratorNetwork) PublishServiceHost(ctx context.Context, p orchestrator.ServicePublication) (string, error) {
	apply := b.mayApply(ctx, p) // read before asRequester drops the caller's roles
	ctx = b.asRequester(ctx, p)
	gatewayID, gatewayChange, err := b.routes.EnsureAppGateway(ctx, p.TenantID, p.ActorID, routing.AppGateway{
		ClusterID: p.ClusterID, Environment: p.Environment, Namespace: p.Namespace, Name: p.Service,
		Host: p.Hostname, Port: p.GatewayPort, Protocol: p.Protocol,
	})
	if err != nil {
		return "", err
	}
	routeChange, err := b.routes.PublishAppRoute(ctx, p.TenantID, p.ActorID, appRouteOf(p, gatewayID))
	if err != nil {
		return "", err
	}
	pending := strings.Fields(gatewayChange + " " + routeChange)
	for _, changeID := range pending {
		if !apply {
			break
		}
		if err := b.routes.ApplyApproved(ctx, p.TenantID, p.ActorID, changeID); err != nil {
			return "", err
		}
	}
	return strings.Join(pending, " "), nil
}

func (b orchestratorNetwork) UnpublishServiceHost(ctx context.Context, p orchestrator.ServicePublication) error {
	return b.routes.RemoveAppRoute(b.asRequester(ctx, p), p.TenantID, p.ActorID, appRouteOf(p, ""))
}

func (b orchestratorNetwork) PublishAppNetwork(ctx context.Context, p orchestrator.AppNetworkPublication) (string, error) {
	ctx = context.WithValue(ctx, middleware.SubjectContextKey, &authz.SubjectContext{ID: p.ActorID, TenantID: p.TenantID})
	hostname, gatewayID, err := b.catalog.EnsureDomainGateway(ctx, p.TenantID, p.Network.DomainID, p.Network.GatewayID)
	if err != nil {
		return "", err
	}
	changeID, err := b.routes.PublishAppRoute(ctx, p.TenantID, p.ActorID, routing.AppRoute{
		Environment: p.Environment, ClusterID: p.ClusterID, Namespace: p.Namespace, Service: p.Service, Port: p.Port,
		Hostname: hostname, GatewayID: gatewayID, Path: p.Network.Path,
	})
	if err != nil {
		return "", err
	}
	if changeID == "" {
		return "domain " + hostname + ": route already up to date", nil
	}
	return "domain " + hostname + ": network change " + changeID + " is not applied yet", nil
}
