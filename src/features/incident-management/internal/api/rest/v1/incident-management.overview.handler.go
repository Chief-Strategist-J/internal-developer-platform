/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ACTIVE INCIDENTS OVERVIEW HANDLER (V.3 role 02, BR-INC-01, BR-INC-03, BR-INC-05)

 1. Role:
    - GET /api/v1/incidents/overview and POST /api/v1/incidents/{incidentId}/timeline.
 2. Invariants:
    - Tenant and actor come from the credential only. Zero inline comments below this header.
*/
package restv1

import (
	"net/http"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type resolvedView struct {
	IncidentID      string    `json:"incidentId"`
	Title           string    `json:"title"`
	Severity        string    `json:"severity"`
	ResolvedAt      time.Time `json:"resolvedAt"`
	DurationSeconds int64     `json:"durationSeconds"`
}

type overviewView struct {
	AsOf          time.Time      `json:"asOf"`
	OpenCount     int            `json:"openCount"`
	Open          []incidentView `json:"open"`
	ResolvedToday []resolvedView `json:"resolvedToday"`
}

func viewOverview(o contracts.Overview, asOf time.Time) overviewView {
	out := overviewView{AsOf: asOf, OpenCount: o.OpenCount, Open: []incidentView{}, ResolvedToday: []resolvedView{}}
	for _, i := range o.Open {
		out.Open = append(out.Open, view(i))
	}
	for _, i := range o.ResolvedToday {
		out.ResolvedToday = append(out.ResolvedToday, resolvedView{IncidentID: i.ID, Title: i.Title, Severity: i.Severity,
			ResolvedAt: i.ResolvedAt.UTC(), DurationSeconds: int64(i.ResolvedAt.Sub(i.OpenedAt).Seconds())})
	}
	return out
}

func (h *IncidentHandler) overview(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	found, err := h.svc.Overview(r.Context(), subject.TenantID, h.maxPage)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, viewOverview(found, time.Now().UTC()))
	return nil
}

type operatorUpdate struct {
	Message string `json:"message"`
}

func (h *IncidentHandler) postUpdate(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return sharedErrors.NewUnauthorizedError("missing subject")
	}
	if err := onlyParams(r); err != nil {
		return err
	}
	var req operatorUpdate
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	cmd := contracts.Command{TenantID: subject.TenantID, Actor: subject.ID, IncidentID: r.PathValue("incidentId")}
	if err := h.svc.PostUpdate(r.Context(), cmd, req.Message); err != nil {
		return err
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, req)
	return nil
}

func (h *IncidentHandler) HandleOverview(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "overview", func(req *http.Request) error { return h.overview(w, req) })
}

func (h *IncidentHandler) HandlePostUpdate(w http.ResponseWriter, r *http.Request) {
	traced(w, r, "post_update", func(req *http.Request) error { return h.postUpdate(w, req) })
}
