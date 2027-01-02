/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT READ HANDLER (V.3 role 02)

 1. Role:
    - GET one incident (with its ETag) and its timeline.
 2. Invariants:
    - Unknown query parameters are 400; the cursor is bound to the incident; responses are not cacheable. Zero inline comments below this header.
*/
package restv1

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const (
	RouteIncidentByID     = "/api/v1/incidents/{incidentId}"
	RouteIncidentTimeline = "/api/v1/incidents/{incidentId}/timeline"
	RouteIncidentOverview = "/api/v1/incidents/overview"
	cursorSeparator       = "~"
)

type timelineView struct {
	Kind       string            `json:"kind"`
	AlertKey   string            `json:"alertKey,omitempty"`
	Detail     map[string]string `json:"detail"`
	OccurredAt time.Time         `json:"occurredAt"`
}

func onlyParams(r *http.Request, names ...string) error {
	for name := range r.URL.Query() {
		if !slices.Contains(names, name) {
			return sharedErrors.NewValidationError("unknown query parameter").AtQuery(name)
		}
	}
	return nil
}

func (h *IncidentHandler) get(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	inc, err := h.svc.Get(r.Context(), subject.TenantID, r.PathValue("incidentId"))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view(inc), int64(inc.Version))
	return nil
}

func (h *IncidentHandler) timeline(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r, "limit", "cursor"); err != nil {
		return err
	}
	id := r.PathValue("incidentId")
	req, err := h.timelineRequest(r, id)
	if err != nil {
		return err
	}
	query, err := timelineQuery(subject.TenantID, id, req.Limit, req.LastID)
	if err != nil {
		return err
	}
	found, err := h.svc.Timeline(r.Context(), query)
	if err != nil {
		return err
	}
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].OccurredAt.UTC().Format(time.RFC3339Nano)+cursorSeparator+found[len(found)-1].Tie)
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, timelineViews(found))
	return nil
}

func (h *IncidentHandler) HandleGet(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "get", func(req *http.Request) error { return h.get(w, req) })
}

func (h *IncidentHandler) HandleTimeline(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "timeline", func(req *http.Request) error { return h.timeline(w, req) })
}

func timelineQuery(tenantID, incidentID string, limit int, lastID string) (contracts.TimelineQuery, error) {
	query := contracts.TimelineQuery{TenantID: tenantID, IncidentID: incidentID, Limit: limit + 1}
	if lastID == "" {
		return query, nil
	}
	at, tie, _ := strings.Cut(lastID, cursorSeparator)
	parsed, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return query, sharedErrors.NewCursorInvalidError("restart the listing without a cursor")
	}
	query.AfterAt, query.AfterTie = &parsed, tie
	return query, nil
}

func timelineViews(entries []contracts.TimelineEntry) []timelineView {
	views := make([]timelineView, 0, len(entries))
	for _, e := range entries {
		views = append(views, timelineView{Kind: e.Kind, AlertKey: e.AlertKey, Detail: e.Detail, OccurredAt: e.OccurredAt.UTC()})
	}
	return views
}

func (h *IncidentHandler) timelineRequest(r *http.Request, incidentID string) (*middleware.PageRequest, error) {
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(RouteIncidentTimeline, incidentID))
	if err != nil {
		return nil, pageLimitError(err, h.maxPage)
	}
	if h.maxPage > 0 && req.Limit > h.maxPage {
		if r.URL.Query().Get("limit") != "" {
			return nil, limitExceedsMaxError(h.maxPage)
		}
		req.Limit = h.maxPage
	}
	return &req, nil
}
