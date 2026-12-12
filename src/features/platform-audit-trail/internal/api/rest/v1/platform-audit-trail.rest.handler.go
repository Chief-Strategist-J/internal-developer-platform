/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST HANDLER (V.3 role 02)

 1. Role:
    - Read-only, keyset-paginated listing of the caller tenant's audit events, oldest first.
 2. Invariants:
    - Tenant comes from the verified token, never from the request.
    - Events are redacted before storage, so data is returned as stored.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"time"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const listFilterName = "audit_events"

type AuditPort interface {
	ListByTenant(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.AuditEvent, error)
}

type AuditHandler struct {
	svc AuditPort
}

func NewAuditHandler(svc AuditPort) *AuditHandler {
	return &AuditHandler{svc: svc}
}

type eventView struct {
	ID            string              `json:"id"`
	Type          string              `json:"type"`
	Source        string              `json:"source"`
	Subject       string              `json:"subject,omitempty"`
	Time          time.Time           `json:"time"`
	Tier          contracts.Tier      `json:"tier"`
	CorrelationID string              `json:"correlationId,omitempty"`
	Redacted      bool                `json:"redacted"`
	Data          contracts.EventData `json:"data"`
}

func (h *AuditHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), contracts.SpanAPIList, func(ctx context.Context) error {
		return h.list(w, r.WithContext(ctx))
	})
}

func (h *AuditHandler) list(w http.ResponseWriter, r *http.Request) error {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil {
		return fail(w, r, instrument.Originate("rejected", sharedErrors.NewUnauthorizedError("missing subject")))
	}
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(listFilterName))
	if err != nil {
		return fail(w, r, instrument.Originate("validation", err))
	}
	req.Limit = min(req.Limit, contracts.MaxListLimit)
	found, err := h.svc.ListByTenant(r.Context(), subject.TenantID, req.LastID, req.Limit+1)
	if err != nil {
		return fail(w, r, err)
	}
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, req.SortKey, found[len(found)-1].ID)
	}
	views := make([]eventView, 0, len(found))
	for _, ev := range found {
		views = append(views, eventView{
			ID: ev.ID, Type: ev.Type, Source: ev.Source, Subject: ev.Subject, Time: ev.Time, Tier: ev.Tier,
			CorrelationID: ev.CorrelationID, Redacted: ev.Redacted, Data: ev.Data,
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, views)
	return nil
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok {
		appErr = sharedErrors.NewDownstreamUnavailableError("audit store unavailable")
	}
	middleware.WriteProblem(w, r, appErr.StatusCode, appErr.CanonicalCode, appErr.Message)
	return err
}
