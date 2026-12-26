/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT ROUTES

  - One rule per route on the infrastructure resource; without RBAC nothing is mounted.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type appRoute struct {
	method, path string
	action       authz.Action
	handler      http.HandlerFunc
}

func (r *DeploymentStrategiesRouter) SetAppRollouts(h *AppRolloutHandler) {
	r.apps = h
}

func (r *DeploymentStrategiesRouter) appRoutes() []appRoute {
	h := r.apps
	if h == nil {
		return nil
	}
	read, write, execute := authz.ActionRead, authz.ActionWrite, authz.ActionExecute
	return []appRoute{
		{http.MethodPost, constants.EndpointNetAppRollouts, write, h.Create},
		{http.MethodGet, constants.EndpointNetAppRollouts, read, h.List},
		{http.MethodGet, constants.EndpointNetAppRolloutByID, read, h.Get},
		{http.MethodGet, constants.EndpointNetAppRolloutStatus, read, h.Status},
		{http.MethodGet, constants.EndpointNetAppRolloutMetrics, read, h.Metrics},
		{http.MethodGet, constants.EndpointNetAppRolloutEvents, read, h.Events},
		{http.MethodPut, constants.EndpointNetAppRolloutTraffic, write, h.SetTraffic},
		{http.MethodPost, constants.EndpointNetAppRolloutPause, execute, h.action(rules.ActionPause, false)},
		{http.MethodPost, constants.EndpointNetAppRolloutResume, execute, h.action(rules.ActionResume, false)},
		{http.MethodPost, constants.EndpointNetAppRolloutPromote, execute, h.action(rules.ActionPromote, false)},
		{http.MethodPost, constants.EndpointNetAppRolloutAbort, execute, h.action(rules.ActionAbort, true)},
		{http.MethodPost, constants.EndpointNetAppRolloutRollback, execute, h.action(rules.ActionRollback, true)},
	}
}

func (r *DeploymentStrategiesRouter) registerAppRollouts(mux *http.ServeMux) {
	if r.rbacMiddle == nil {
		return
	}
	for _, route := range r.appRoutes() {
		next := route.handler
		if r.idempMiddle != nil && route.method == http.MethodPost {
			next = r.idempMiddle.WrapRequired(route.path, next)
		}
		traced := instrument.TracedHandler(contracts.FeatureName+".api "+route.path, next)
		mux.HandleFunc(route.method+" "+route.path, r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, route.action, traced))
	}
}

func (r *DeploymentStrategiesRouter) appRolloutRoutes() []kernel.Route {
	out := []kernel.Route{}
	for _, route := range r.appRoutes() {
		out = append(out, kernel.Route{Method: route.method, Pattern: route.path, Handler: route.handler})
	}
	return out
}
