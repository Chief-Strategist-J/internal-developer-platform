/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR TO DOMAINS AND ROUTING BRIDGE (X-03)

  - Runs as the deployment requester so each change keeps its author, Git commit and approval rule.
*/
package bridges

import (
	"context"

	orchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/routing"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type orchestratorNetwork struct {
	catalog *servicecatalog.ServiceCatalogModule
	routes  *routing.RoutingModule
}

func NewOrchestratorNetworkBridge(catalog *servicecatalog.ServiceCatalogModule, routes *routing.RoutingModule) orchestrator.AppNetworkBridge {
	return orchestratorNetwork{catalog: catalog, routes: routes}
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
	return "domain " + hostname + ": network change " + changeID + " created, not yet applied", nil
}
