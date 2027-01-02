/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OVERVIEW SETTINGS AND UPTIME ROUTES (V.3 role 01, BR-SW-05)

 1. Role:
    - GET and PUT overview settings, GET uptime bars.
 2. Invariants:
    - days is the only query parameter of the uptime read. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"strconv"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func (h *OperationsHandler) uptime(w http.ResponseWriter, r *http.Request) {
	days := h.svc.Settings().Overview.UptimeDays
	if raw := r.URL.Query().Get("days"); raw != "" {
		days, _ = strconv.Atoi(raw)
	}
	opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, _ string) (any, error) {
		return h.svc.Uptime(ctx, tenantID, days)
	})
}

func (h *OperationsHandler) uptimeRoutes() []opsRoute {
	read, write, svc := authz.ActionRead, authz.ActionUpdate, h.svc
	return []opsRoute{
		{http.MethodGet, contracts.RouteOverviewSettings, read, opsRead(func(ctx context.Context, t, _ string) (any, error) {
			return svc.OverviewSettings(ctx, t)
		}), nil},
		{http.MethodPut, contracts.RouteOverviewSettings, write, opsBody(http.StatusOK, func(ctx context.Context, _ *http.Request, t, a string, in contracts.OverviewSettings) (any, error) {
			return svc.SaveOverviewSettings(ctx, service.Actor{TenantID: t, ActorID: a}, in)
		}), nil},
		{http.MethodGet, contracts.RouteOverviewHotHosts, read, opsRead(func(ctx context.Context, t, _ string) (any, error) { return svc.HotHosts(ctx, t) }), nil},
		{http.MethodGet, contracts.RouteOverviewUptime, read, h.uptime, []string{"days"}},
	}
}
