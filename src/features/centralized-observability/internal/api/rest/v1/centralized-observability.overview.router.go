/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW ROUTES (V.3 role 01, BR-SW-05)

 1. Role:
    - Saved view CRUD and the service status read, mounted with the operations routes.
 2. Invariants:
    - Reads need observability:read; writes need observability:update, an Idempotency-Key and If-Match when versioned.
    - A tenant admin is a subject allowed auth:write, as for the tenant access settings.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func viewer(ctx context.Context, tenantID string) service.Actor {
	who := service.Actor{TenantID: tenantID}
	if subject := middleware.GetSubjectFromContext(ctx); subject != nil {
		who.ActorID = subject.ID
	}
	return who
}

func (h *OperationsHandler) viewAccess(ctx context.Context) service.ViewAccess {
	return service.ViewAccess{Admin: h.tenantAdmin(ctx), Cap: middleware.CurrentAPIConfig().Page.MaxLimit}
}

func (h *OperationsHandler) latency(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, _ string) (any, error) {
		return h.svc.Latency(ctx, tenantID, query.Get("range"), query.Get("serviceName"))
	})
}

func (h *OperationsHandler) views(w http.ResponseWriter, r *http.Request) {
	opsPage(w, r, func(v contracts.SavedView) string { return v.ID }, func(ctx context.Context, tenantID, after string, limit int) ([]contracts.SavedView, error) {
		return h.svc.ListViews(ctx, viewer(ctx, tenantID), after, limit)
	})
}

func (h *OperationsHandler) deleteView(w http.ResponseWriter, r *http.Request) {
	version, ok := opsVersion(w, r)
	if !ok {
		return
	}
	opsReply(w, r, http.StatusNoContent, func(ctx context.Context, tenantID, actorID string) (any, error) {
		return nil, h.svc.DeleteView(ctx, service.Actor{TenantID: tenantID, ActorID: actorID}, h.viewAccess(ctx), r.PathValue("id"), version)
	})
}

func (h *OperationsHandler) overviewRoutes() []opsRoute {
	const get, post, put, del = http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete
	read, write, svc := authz.ActionRead, authz.ActionUpdate, h.svc
	return []opsRoute{
		{get, contracts.RouteOverviewViews, read, h.views, []string{"limit", "cursor"}},
		{post, contracts.RouteOverviewViews, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.SavedViewSpec) (any, error) {
			return svc.CreateView(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), in)
		}), nil},
		{get, contracts.RouteOverviewView, read, func(w http.ResponseWriter, r *http.Request) {
			opsReply(w, r, http.StatusOK, func(ctx context.Context, t, a string) (any, error) {
				return svc.GetView(ctx, service.Actor{TenantID: t, ActorID: a}, r.PathValue("id"))
			})
		}, nil},
		{put, contracts.RouteOverviewView, write, opsPatch(func(ctx context.Context, r *http.Request, t, a string, v int64, in contracts.SavedViewSpec) (any, error) {
			return svc.ReplaceView(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), contracts.SavedView{ID: r.PathValue("id"), Version: v, SavedViewSpec: in})
		}), nil},
		{del, contracts.RouteOverviewView, write, h.deleteView, nil},
		{get, contracts.RouteOverviewLatency, read, h.latency, []string{"range", "serviceName"}},
		{get, contracts.RouteOverviewServiceStatus, read, opsRead(func(ctx context.Context, t, _ string) (any, error) { return svc.ServiceStatus(ctx, t) }), nil},
	}
}
