/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing APPLICATION ROUTE PUBLIC SURFACE (V.3 role 13, X-05)

  - Publishes a deployed application route for another feature, authored by the authenticated principal.
*/
package routing

import (
	"context"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/service"
)

type AppRoute = service.AppRoute

func (m *RoutingModule) PublishAppRoute(ctx context.Context, tenantID, actorID string, route AppRoute) (string, error) {
	return m.service.PublishAppRoute(ctx, contracts.Scope{TenantID: tenantID, ActorID: actorID}, route)
}
