/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh REST ROUTER

  - One authorization rule per route on the infrastructure resource; enrollment writes require an idempotency key.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type MeshRouter struct {
	handler     *MeshHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewMeshRouter(h *MeshHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *MeshRouter {
	return &MeshRouter{handler: h, rbacMiddle: rbac, idempMiddle: idemp}
}

func (r *MeshRouter) route(mux *http.ServeMux, method, path string, next http.HandlerFunc) {
	action := authz.ActionRead
	if method != http.MethodGet {
		action = authz.ActionWrite
	}
	traced := instrument.TracedHandler(contracts.SpanPrefix+".api "+path, next)
	mux.HandleFunc(method+" "+path, r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, traced))
}

func (r *MeshRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerOverview(mux)
	r.registerServices(mux)
	r.registerEnrollment(mux)
	r.route(mux, http.MethodGet, contracts.EndpointSettings, one(r.handler.service.PlatformSettings))
	r.route(mux, http.MethodPut, contracts.EndpointSettings, r.handler.SaveSettings)
}

func (r *MeshRouter) registerOverview(mux *http.ServeMux) {
	h, s := r.handler, r.handler.service
	r.route(mux, http.MethodGet, constants.EndpointMesh, one(s.Overview))
	r.route(mux, http.MethodGet, constants.EndpointMeshStatus, one(s.Status))
	r.route(mux, http.MethodGet, constants.EndpointMeshVersion, one(s.Version))
	r.route(mux, http.MethodGet, constants.EndpointMeshCapabilities, one(s.Capabilities))
	r.route(mux, http.MethodGet, constants.EndpointMeshControlPlane, one(s.ControlPlane))
	r.route(mux, http.MethodGet, constants.EndpointMeshNamespaces, list(func(q *http.Request, scope contracts.Scope) ([]contracts.Namespace, error) {
		return s.Namespaces(q.Context(), scope)
	}, func(n contracts.Namespace) string { return n.Name }))
	r.route(mux, http.MethodGet, constants.EndpointMeshWorkloads, list(filtered(s.Workloads), workloadKey))
	r.route(mux, http.MethodGet, constants.EndpointMeshServices, list(filtered(s.Services), func(x contracts.Service) string { return x.ID }))
	r.route(mux, http.MethodGet, constants.EndpointMeshTopology, h.Topology)
}

func filtered[T any](load func(context.Context, contracts.Scope, string) ([]T, error)) func(*http.Request, contracts.Scope) ([]T, error) {
	return func(q *http.Request, scope contracts.Scope) ([]T, error) {
		return load(q.Context(), scope, q.URL.Query().Get(contracts.QueryNamespace))
	}
}

func workloadKey(w contracts.Workload) string {
	return w.Namespace + "/" + w.Kind + "/" + w.Name + "/" + w.Version
}

func (r *MeshRouter) registerServices(mux *http.ServeMux) {
	h, s := r.handler, r.handler.service
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceByID, h.Service)
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceVersions, ofService(s.Versions, func(v contracts.ServiceVersion) string { return v.Version }))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceEndpoints, ofService(s.Endpoints, func(e contracts.Endpoint) string { return e.Address }))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceRoutes, ofService(s.Routes, service.RouteKey))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceDependencies, windowed(s.Dependencies))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceCallers, windowed(s.Callers))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceTraffic, windowed(s.Traffic))
	r.route(mux, http.MethodGet, constants.EndpointMeshServiceHealth, windowed(s.Health))
}

func (r *MeshRouter) registerEnrollment(mux *http.ServeMux) {
	h := r.handler
	r.route(mux, http.MethodPost, constants.EndpointMeshNamespaceValidate, h.Validate)
	r.route(mux, http.MethodPost, constants.EndpointMeshNamespaceEnroll, r.idempMiddle.WrapRequired(constants.EndpointMeshNamespaceEnroll, h.Enroll))
	r.route(mux, http.MethodPost, constants.EndpointMeshNamespaceUnenroll, r.idempMiddle.WrapRequired(constants.EndpointMeshNamespaceUnenroll, h.Unenroll))
}
