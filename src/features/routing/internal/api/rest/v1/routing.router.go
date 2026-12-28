/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing REST ROUTER

  - One authorization rule per route; POST and PATCH changes require an idempotency key.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type RoutingRouter struct {
	handler     *RoutingHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewRoutingRouter(h *RoutingHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *RoutingRouter {
	return &RoutingRouter{handler: h, rbacMiddle: rbac, idempMiddle: idemp}
}

type mount struct {
	mux    *http.ServeMux
	router *RoutingRouter
}

func (m mount) route(method, path string, permission authz.Action, next http.HandlerFunc) {
	traced := instrument.TracedHandler(contracts.SpanPrefix+".api "+path, next)
	m.mux.HandleFunc(method+" "+path, m.router.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, permission, traced))
}

func (m mount) get(path string, next http.HandlerFunc) {
	m.route(http.MethodGet, path, authz.ActionRead, next)
}

func (m mount) put(path string, next http.HandlerFunc) {
	m.route(http.MethodPut, path, authz.ActionWrite, next)
}

func (m mount) post(path string, permission authz.Action, next http.HandlerFunc) {
	m.route(http.MethodPost, path, permission, m.router.idempMiddle.WrapRequired(path, next))
}

type kindPaths struct {
	kind, collection, item, validate string
}

var resourcePaths = []kindPaths{
	{contracts.ResourceKindGateway, constants.EndpointRoutingGateways, constants.EndpointRoutingGatewayByID, constants.EndpointRoutingGatewayValidate},
	{contracts.ResourceKindVirtualService, constants.EndpointRoutingVirtualServices, constants.EndpointRoutingVirtualServiceByID, constants.EndpointRoutingVirtualServiceValidate},
	{contracts.ResourceKindDestinationRule, constants.EndpointRoutingDestinationRules, constants.EndpointRoutingDestinationRuleByID, constants.EndpointRoutingDestinationRuleValidate},
	{contracts.ResourceKindServiceEntry, constants.EndpointRoutingServiceEntrys, constants.EndpointRoutingServiceEntryByID, constants.EndpointRoutingServiceEntryValidate},
	{contracts.ResourceKindEgressGateway, constants.EndpointRoutingEgressGateways, constants.EndpointRoutingEgressGatewayByID, ""},
}

func (r *RoutingRouter) RegisterRoutes(mux *http.ServeMux) {
	m := mount{mux: mux, router: r}
	for _, paths := range resourcePaths {
		r.registerResource(m, paths)
	}
	r.registerGatewayViews(m)
	r.registerChildren(m)
	r.registerPolicy(m)
	r.registerChanges(m)
	r.registerPlatform(m)
}

func (r *RoutingRouter) registerResource(m mount, p kindPaths) {
	h := r.handler
	m.get(p.collection, h.list(p.kind))
	m.post(p.collection, authz.ActionWrite, h.create(p.kind))
	m.get(p.item, h.read(p.kind, whole))
	m.route(http.MethodPatch, p.item, authz.ActionWrite, r.idempMiddle.WrapRequired(p.item, h.patch(p.kind)))
	m.route(http.MethodDelete, p.item, authz.ActionDelete, h.remove(p.kind))
	if p.validate != "" {
		m.route(http.MethodPost, p.validate, authz.ActionWrite, h.validate(p.kind))
	}
}

func (r *RoutingRouter) registerGatewayViews(m mount) {
	h, kind := r.handler, contracts.ResourceKindGateway
	m.get(constants.EndpointRoutingGatewayListeners, children(h, kind, listeners, listenerID))
	m.get(constants.EndpointRoutingGatewayRoutes, children(h, kind, h.gatewayRoutes, resourceID))
	m.get(constants.EndpointRoutingGatewayStatus, h.read(kind, h.gatewayStatus))
	m.get(constants.EndpointRoutingGatewayAddresses, children(h, kind, h.gatewayAddresses, addressID))
}

func (r *RoutingRouter) registerChildren(m mount) {
	h := r.handler
	m.get(constants.EndpointRoutingVirtualServiceRoutes, children(h, contracts.ResourceKindVirtualService, routes, routeKey))
	m.post(constants.EndpointRoutingVirtualServiceRoutes, authz.ActionWrite, h.editRoutes(newRoute, addRoute))
	m.route(http.MethodPatch, constants.EndpointRoutingVirtualServiceRouteByID, authz.ActionWrite,
		r.idempMiddle.WrapRequired(constants.EndpointRoutingVirtualServiceRouteByID, h.editRoutes(newRoute, patchRoute)))
	m.route(http.MethodDelete, constants.EndpointRoutingVirtualServiceRouteByID, authz.ActionDelete,
		h.editRoutes(func() any { return nil }, deleteRoute))
	m.put(constants.EndpointRoutingVirtualServiceRouteOrder,
		h.editRoutes(func() any { return &contracts.ReorderRoutesRequest{} }, orderRoutes))
	m.get(constants.EndpointRoutingVirtualServiceHistory, h.history)
	m.get(constants.EndpointRoutingDestinationRuleSubsets, children(h, contracts.ResourceKindDestinationRule, subsets, subsetID))
	m.put(constants.EndpointRoutingDestinationRuleSubsets, h.putSubsets())
	m.put(constants.EndpointRoutingDestinationRuleTrafficPolicy, h.putConnectionPolicy())
	m.get(constants.EndpointRoutingServiceEntryEndpoints, children(h, contracts.ResourceKindServiceEntry, endpoints, endpointID))
}

func (r *RoutingRouter) registerPolicy(m mount) {
	h := r.handler
	m.get(constants.EndpointRoutingAppTrafficPolicy, h.policy)
	m.put(constants.EndpointRoutingAppTrafficPolicy, h.putPolicy)
	m.put(constants.EndpointRoutingAppTrafficTimeouts, h.patchPolicy(timeoutEdit))
	m.put(constants.EndpointRoutingAppTrafficRetries, h.patchPolicy(retriesEdit))
	m.put(constants.EndpointRoutingAppTrafficLoadBalancing, h.patchPolicy(balancingEdit))
	m.put(constants.EndpointRoutingAppTrafficCircuitBreaker, h.patchPolicy(breakerEdit))
	m.get(constants.EndpointRoutingAppTrafficHistory, h.policyHistory)
}

func (r *RoutingRouter) registerChanges(m mount) {
	h := r.handler
	m.get(constants.EndpointRoutingNetworkChanges, h.changes)
	m.get(constants.EndpointRoutingNetworkChangeByID, h.change)
	m.get(constants.EndpointRoutingNetworkChangeDiff, h.diff)
	m.get(constants.EndpointRoutingNetworkChangeStatus, h.changeStatus)
	m.post(constants.EndpointRoutingNetworkChangeApprove, authz.ActionExecute, h.approve)
	m.post(constants.EndpointRoutingNetworkChangeApply, authz.ActionExecute, h.apply)
	m.post(constants.EndpointRoutingNetworkChangeRollback, authz.ActionExecute, h.rollback)
	m.get(constants.EndpointRoutingDeliverySettings, h.delivery)
	m.put(constants.EndpointRoutingDeliverySettings, h.saveDelivery)
}

func (r *RoutingRouter) registerPlatform(m mount) {
	h := r.handler
	m.get(constants.EndpointRoutingPlatformSettings, h.platform)
	m.put(constants.EndpointRoutingPlatformSettings, h.savePlatform)
	m.get(constants.EndpointRoutingGitHosts, h.gitHosts)
	m.post(constants.EndpointRoutingGitHosts, authz.ActionWrite, h.addGitHost)
	m.route(http.MethodDelete, constants.EndpointRoutingGitHostByName, authz.ActionDelete, h.removeGitHost)
}
