/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TELEMETRY ROUTER (V.3 roles 01, 02)

 1. Role:
    - Mounts the telemetry read routes behind the same guard as /api/v1/monitoring and writes their pages.
 2. Invariants:
    - GET only, observability:read, fails closed. Unknown or repeated query parameters are 400.
    - The cursor is bound to the path and every filter parameter. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"net/url"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func (m *MonitoringRouter) RegisterTelemetryRoutes(mux *http.ServeMux) {
	for _, route := range m.handler.svc.TelemetryRoutes() {
		handler := m.handler.telemetryList(route)
		if len(route.Items) == 0 {
			handler = m.handler.telemetryObject(route)
		}
		monitoringQueryNames[route.Route] = telemetryQueryNames(route)
		m.mount(mux, route.Route, http.MethodGet, authz.ActionRead, noStore(handler))
	}
	monitoringQueryNames[contracts.RouteTelemetryNetworkFlows] = []string{contracts.QueryParamLimit, contracts.QueryParamCursor}
	m.mount(mux, contracts.RouteTelemetryNetworkFlows, http.MethodGet, authz.ActionRead, noStore(m.handler.networkFlows))
	m.mount(mux, contracts.RouteTelemetryTarget, http.MethodGet, authz.ActionRead, noStore(m.handler.telemetryTarget))
}

func telemetryQueryNames(route contracts.TelemetryRoute) []string {
	var names []string
	for _, param := range route.Operation.Params {
		names = append(names, param.Name)
	}
	if len(route.Items) > 0 {
		names = append(names, contracts.QueryParamLimit, contracts.QueryParamCursor)
	}
	return names
}

func noStore(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

func (h *MonitoringHandler) telemetryTarget(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) > 0 {
		middleware.WriteProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", contracts.MsgInvalidQuery)
		return
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.MonitoringTarget, error) {
		return h.svc.Target(ctx, tenantID, r.PathValue("targetId"))
	})
}

func (h *MonitoringHandler) telemetryObject(route contracts.TelemetryRoute) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		given := r.URL.Query()
		if id := r.PathValue("id"); id != "" {
			if given.Has("id") {
				middleware.WriteProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", contracts.MsgInvalidQuery)
				return
			}
			given.Set("id", id)
		}
		monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.SourceResponse, error) {
			return h.svc.Telemetry(ctx, tenantID, route, given, 0)
		})
	}
}

func (h *MonitoringHandler) telemetryList(route contracts.TelemetryRoute) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeItemPage(w, r, func(tenantID string, filters url.Values, limit int) ([]service.KeyedItem, error) {
			return h.svc.TelemetryItems(r.Context(), tenantID, route, filters, limit)
		})
	}
}

func (h *MonitoringHandler) networkFlows(w http.ResponseWriter, r *http.Request) {
	if len(unpagedQuery(r)) > 0 {
		middleware.WriteProblem(w, r, http.StatusBadRequest, "VALIDATION_FAILED", contracts.MsgInvalidQuery)
		return
	}
	writeItemPage(w, r, func(tenantID string, _ url.Values, limit int) ([]service.KeyedItem, error) {
		return h.svc.NetworkFlows(r.Context(), tenantID, limit)
	})
}

func writeItemPage(w http.ResponseWriter, r *http.Request, fetch func(string, url.Values, int) ([]service.KeyedItem, error)) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	filters := unpagedQuery(r)
	hash := middleware.BuildFilterHash(r.URL.Path, filters.Encode())
	if _, err := middleware.ParsePageRequest(r, hash); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	items, err := fetch(tenantID, filters, middleware.CurrentAPIConfig().Page.MaxLimit)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pagedReq, err := paginate(r, items, func(i service.KeyedItem) string { return i.Key }, hash)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	out := make([]contracts.TelemetryItem, 0, len(paged))
	for _, item := range paged {
		out = append(out, item.Value)
	}
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, out)
}

func unpagedQuery(r *http.Request) url.Values {
	filters := r.URL.Query()
	filters.Del("limit")
	filters.Del("cursor")
	return filters
}
