/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE REST ROUTER (V.3 role 01)

1. Purpose:
   - Registers the IaC REST v1 routes on the ServeMux behind RBAC (read, write, delete) and mandatory Idempotency-Key on every mutation.
2. Invariants:
   - Closed method sets: any other method answers 405 ProblemDetails with Allow.
   - Verb suffixes (:approve, :cancel, :accept, :resolve, /events) are dispatched here, never inside handlers.
   - Zero inline comments below this header.
*/

package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	PathBase         = "/api/v1/iac"
	PathModules      = PathBase + "/modules"
	PathRequests     = PathBase + "/requests"
	PathRequestsPlan = PathRequests + ":plan"
	PathRuns         = PathBase + "/runs"
	PathResources    = PathBase + "/resources"
	PathCost         = PathBase + "/cost"
	PathSavings      = PathBase + "/savings"
	PathDrift        = PathBase + "/drift"
	PathSettings     = PathBase + "/settings"

	suffixApprove = ":approve"
	suffixCancel  = ":cancel"
	suffixEvents  = "/events"
	suffixAccept  = ":accept"
	suffixResolve = ":resolve"

	segVersions      = "versions"
	segPrice         = "price"
	modulePriceParts = 4

	queryStatus = "status"
	queryEnv    = "env"
	queryCloud  = "cloud"
	queryStack  = "stack"

	contentTypeSSE = "text/event-stream"
)

type InfrastructureAsCodeRouter struct {
	h     *InfrastructureAsCodeHandler
	rbac  *middleware.RBACMiddleware
	idemp *middleware.IdempotencyMiddleware
}

func NewInfrastructureAsCodeRouter(h *InfrastructureAsCodeHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *InfrastructureAsCodeRouter {
	return &InfrastructureAsCodeRouter{h: h, rbac: rbac, idemp: idemp}
}

func (r *InfrastructureAsCodeRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return next
	}
	return r.rbac.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *InfrastructureAsCodeRouter) mutate(pattern string, action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.idemp != nil {
		next = r.idemp.WrapRequired(pattern, next)
	}
	return r.guard(action, next)
}

type verbs map[string]http.HandlerFunc

func (v verbs) serve(w http.ResponseWriter, req *http.Request) {
	if h, ok := v[req.Method]; ok {
		h(w, req)
		return
	}
	allowed := make([]string, 0, len(v))
	for m := range v {
		allowed = append(allowed, m)
	}
	middleware.WriteMethodNotAllowed(w, req, allowed...)
}

func suffixed(table map[string]verbs, fallback verbs) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		for suffix, v := range table {
			if strings.HasSuffix(req.URL.Path, suffix) {
				v.serve(w, req)
				return
			}
		}
		fallback.serve(w, req)
	}
}

func (r *InfrastructureAsCodeRouter) runs() http.HandlerFunc {
	table := map[string]verbs{
		suffixApprove: {http.MethodPost: r.mutate(PathRuns, authz.ActionWrite, r.h.ApproveRun())},
		suffixCancel:  {http.MethodPost: r.mutate(PathRuns, authz.ActionWrite, r.h.CancelRun())},
		suffixEvents:  {http.MethodGet: r.guard(authz.ActionRead, r.h.RunEvents())},
	}
	return suffixed(table, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.GetRun())})
}

func (r *InfrastructureAsCodeRouter) savings() http.HandlerFunc {
	table := map[string]verbs{suffixAccept: {http.MethodPost: r.mutate(PathSavings, authz.ActionWrite, r.h.AcceptSavings())}}
	return suffixed(table, verbs{})
}

func (r *InfrastructureAsCodeRouter) drift() http.HandlerFunc {
	table := map[string]verbs{suffixResolve: {http.MethodPost: r.mutate(PathDrift, authz.ActionWrite, r.h.ResolveDrift())}}
	return suffixed(table, verbs{})
}

func (r *InfrastructureAsCodeRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(PathModules, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.Modules())}.serve)
	mux.HandleFunc(PathModules+"/", verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ModulePrice())}.serve)
	mux.HandleFunc(PathRequestsPlan, verbs{http.MethodPost: r.mutate(PathRequestsPlan, authz.ActionRead, r.h.PlanPreview())}.serve)
	mux.HandleFunc(PathRequests, verbs{http.MethodPost: r.mutate(PathRequests, authz.ActionWrite, r.h.CreateRun())}.serve)
	mux.HandleFunc(PathRuns, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListRuns())}.serve)
	mux.HandleFunc(PathRuns+"/", r.runs())
	mux.HandleFunc(PathResources, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListResources())}.serve)
	mux.HandleFunc(PathResources+"/", verbs{
		http.MethodPatch:  r.mutate(PathResources, authz.ActionWrite, r.h.PatchResource()),
		http.MethodDelete: r.mutate(PathResources, authz.ActionDelete, r.h.DeleteResource()),
	}.serve)
	mux.HandleFunc(PathCost, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.Cost())}.serve)
	mux.HandleFunc(PathSavings, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListSavings())}.serve)
	mux.HandleFunc(PathSavings+"/", r.savings())
	mux.HandleFunc(PathDrift, verbs{http.MethodGet: r.guard(authz.ActionRead, r.h.ListDrift())}.serve)
	mux.HandleFunc(PathDrift+"/", r.drift())
	mux.HandleFunc(PathSettings, verbs{
		http.MethodGet: r.guard(authz.ActionRead, r.h.GetSettings()),
		http.MethodPut: r.mutate(PathSettings, authz.ActionWrite, r.h.PutSettings()),
	}.serve)
	r.registerProgramRoutes(mux)
}

func (r *InfrastructureAsCodeRouter) KernelRoutes() []kernel.Route {
	route := func(method, pattern string, h http.HandlerFunc) kernel.Route {
		return kernel.Route{Method: method, Pattern: pattern, Handler: h}
	}
	base := []kernel.Route{
		route(http.MethodGet, PathModules, r.h.Modules()), route(http.MethodGet, PathModules+"/", r.h.ModulePrice()),
		route(http.MethodPost, PathRequestsPlan, r.h.PlanPreview()), route(http.MethodPost, PathRequests, r.h.CreateRun()),
		route(http.MethodGet, PathRuns, r.h.ListRuns()), route(http.MethodGet, PathRuns+"/", r.h.GetRun()),
		route(http.MethodGet, PathResources, r.h.ListResources()), route(http.MethodPatch, PathResources+"/", r.h.PatchResource()),
		route(http.MethodDelete, PathResources+"/", r.h.DeleteResource()), route(http.MethodGet, PathCost, r.h.Cost()),
		route(http.MethodGet, PathSavings, r.h.ListSavings()), route(http.MethodPost, PathSavings+"/", r.h.AcceptSavings()),
		route(http.MethodGet, PathDrift, r.h.ListDrift()), route(http.MethodPost, PathDrift+"/", r.h.ResolveDrift()),
		route(http.MethodGet, PathSettings, r.h.GetSettings()), route(http.MethodPut, PathSettings, r.h.PutSettings()),
	}
	return append(base, r.programKernelRoutes()...)
}
