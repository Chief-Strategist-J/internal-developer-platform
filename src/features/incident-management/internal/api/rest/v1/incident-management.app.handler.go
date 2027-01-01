/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT APP INCIDENTS HANDLER (V.3 role 02)

 1. Role:
    - Exposes GET /api/v1/apps/{appId}/incidents with principal verification and cursor pagination.
 2. Invariants:
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

type appIncidentPort interface {
	ListByApp(ctx context.Context, q contracts.AppIncidentQuery) ([]contracts.Incident, error)
}

func (h *IncidentHandler) listByApp(w http.ResponseWriter, r *http.Request) error {
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		return err
	}
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil || strings.TrimSpace(subject.TenantID) == "" {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	req, err := parsePage(r, h.maxPage)
	if err != nil {
		return err
	}
	appSvc, ok := h.svc.(appIncidentPort)
	if !ok {
		return sharedErrors.NewInternalError("app incidents service unavailable")
	}
	found, err := appSvc.ListByApp(r.Context(), contracts.AppIncidentQuery{
		TenantID: subject.TenantID, AppID: r.PathValue("appId"),
		Status: strings.TrimSpace(r.URL.Query().Get("status")), AfterID: req.LastID, Limit: req.Limit + 1,
	})
	if err != nil {
		return err
	}
	emitAppIncidentsPage(w, r, req, found)
	return nil
}

func emitAppIncidentsPage(w http.ResponseWriter, r *http.Request, req middleware.PageRequest, found []contracts.Incident) {
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].ID)
	}
	items := make([]contracts.AppIncident, 0, len(found))
	for _, inc := range found {
		items = append(items, toAppIncident(inc, r.PathValue("appId")))
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, contracts.AppIncidentPage{Items: items})
}

func toAppIncident(inc contracts.Incident, appID string) contracts.AppIncident {
	out := contracts.AppIncident{
		TenantID: inc.TenantID, ID: inc.ID, AppID: appID, Environment: inc.Environment,
		Title: inc.Title, Severity: strings.ToUpper(string(inc.Severity)),
		Status: mapIncidentStateToAppStatus(string(inc.State)), OpenedAt: inc.OpenedAt.UTC(),
		Href: constants.EndpointIncidents + "/" + inc.ID,
	}
	if inc.AcknowledgedAt != nil {
		t := inc.AcknowledgedAt.UTC()
		out.AcknowledgedAt = &t
	}
	if inc.ResolvedAt != nil {
		t := inc.ResolvedAt.UTC()
		out.ResolvedAt = &t
	}
	return out
}

func mapIncidentStateToAppStatus(state string) string {
	switch state {
	case "acknowledged", "monitoring":
		return "ACKNOWLEDGED"
	case "resolved":
		return "RESOLVED"
	default:
		return "OPEN"
	}
}

func (h *IncidentHandler) HandleListAppIncidents(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "list_by_app", func(req *http.Request) error { return h.listByApp(w, req) })
}
