/*
ALGORITHM & ARCHITECTURE BLUEPRINT: REGION AND STATUS PAGE ROUTES (V.3 role 01, BR-REG-01, BR-STS-02)

 1. Role:
    - Probe region and status page routes, and the one public share link read.
 2. Invariants:
    - The public route takes only the token header, answers 404 for any bad token and is never cached. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"slices"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func (h *OperationsHandler) extraRoutes() []opsRoute {
	return slices.Concat(h.regionRoutes(), h.pageRoutes(), h.linkRoutes())
}

func (h *OperationsHandler) regionRoutes() []opsRoute {
	const get, post, del = http.MethodGet, http.MethodPost, http.MethodDelete
	read, write, svc := authz.ActionRead, authz.ActionUpdate, h.svc
	return []opsRoute{
		{get, contracts.RouteOverviewRegions, read, h.regionReport, []string{"limit", "cursor"}},
		{get, contracts.RouteProbeRegions, read, func(w http.ResponseWriter, r *http.Request) {
			opsPage(w, r, func(p contracts.ProbeRegion) string { return p.ID }, svc.ListRegions)
		}, []string{"limit", "cursor"}},
		{post, contracts.RouteProbeRegions, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.ProbeRegionSpec) (any, error) {
			return svc.CreateRegion(ctx, service.Actor{TenantID: t, ActorID: a}, middleware.CurrentAPIConfig().Page.MaxLimit, in)
		}), nil},
		{del, contracts.RouteProbeRegion, write, h.deleteVersioned(svc.DeleteRegion), nil},
	}
}

func (h *OperationsHandler) pageRoutes() []opsRoute {
	const get, post, put, del = http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete
	read, write, svc := authz.ActionRead, authz.ActionUpdate, h.svc
	return []opsRoute{
		{get, contracts.RouteStatusPages, read, func(w http.ResponseWriter, r *http.Request) {
			opsPage(w, r, func(p contracts.StatusPage) string { return p.ID }, svc.ListPages)
		}, []string{"limit", "cursor"}},
		{post, contracts.RouteStatusPages, write, opsBody(http.StatusCreated, func(ctx context.Context, _ *http.Request, t, a string, in contracts.StatusPageSpec) (any, error) {
			return svc.CreatePage(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), in)
		}), nil},
		{put, contracts.RouteStatusPage, write, opsPatch(func(ctx context.Context, r *http.Request, t, a string, v int64, in contracts.StatusPageSpec) (any, error) {
			return svc.ReplacePage(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), contracts.StatusPage{ID: r.PathValue("id"), Version: v, StatusPageSpec: in})
		}), nil},
		{del, contracts.RouteStatusPage, write, h.deleteVersioned(func(ctx context.Context, who service.Actor, id string, version int64) error {
			return svc.DeletePage(ctx, who, h.viewAccess(ctx), id, version)
		}), nil},
		{get, contracts.RouteStatusPageView, read, opsRead(func(ctx context.Context, t, id string) (any, error) { return svc.PageView(ctx, t, id) }), nil},
	}
}

func (h *OperationsHandler) linkRoutes() []opsRoute {
	const get, post, del = http.MethodGet, http.MethodPost, http.MethodDelete
	read, write, svc := authz.ActionRead, authz.ActionUpdate, h.svc
	return []opsRoute{
		{get, contracts.RouteStatusPageLinks, read, func(w http.ResponseWriter, r *http.Request) {
			opsPage(w, r, func(l contracts.ShareLink) string { return l.ID }, func(ctx context.Context, t, after string, limit int) ([]contracts.ShareLink, error) {
				return svc.ListLinks(ctx, h.viewAccess(ctx), contracts.LinkQuery{TenantID: t, PageID: r.PathValue("id"), AfterID: after, Limit: limit})
			})
		}, []string{"limit", "cursor"}},
		{post, contracts.RouteStatusPageLinks, write, opsBody(http.StatusCreated, func(ctx context.Context, r *http.Request, t, a string, in contracts.ShareLinkSpec) (any, error) {
			return svc.CreateLink(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), r.PathValue("id"), in)
		}), nil},
		{del, contracts.RouteStatusPageLink, write, func(w http.ResponseWriter, r *http.Request) {
			opsReply(w, r, http.StatusNoContent, func(ctx context.Context, t, a string) (any, error) {
				return nil, svc.RevokeLink(ctx, service.Actor{TenantID: t, ActorID: a}, h.viewAccess(ctx), r.PathValue("id"), r.PathValue("linkId"))
			})
		}, nil},
	}
}

func (h *OperationsHandler) deleteVersioned(run func(ctx context.Context, who service.Actor, id string, version int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version, ok := opsVersion(w, r)
		if !ok {
			return
		}
		opsReply(w, r, http.StatusNoContent, func(ctx context.Context, tenantID, actorID string) (any, error) {
			return nil, run(ctx, service.Actor{TenantID: tenantID, ActorID: actorID}, r.PathValue("id"), version)
		})
	}
}

func (h *OperationsHandler) regionReport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	report, err := h.svc.Regions(r.Context(), tenantID)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	rows, paged, err := middleware.PaginateSlice(r, report.Regions, func(s contracts.RegionStatus) string { return s.ID }, middleware.BuildFilterHash(r.URL.Path))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	report.Regions = rows
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, paged, http.StatusOK, report)
}

func (h *OperationsHandler) sharedStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	view, err := h.svc.SharedView(r.Context(), r.Header.Get(contracts.HeaderShareToken))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}
