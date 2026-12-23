/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST HANDLER (V.3 role 02)

 1. Role:
    - Read-only, keyset-paginated listing of the caller tenant's audit events, oldest first.
 2. Invariants:
    - Tenant comes from the verified token, never from the request.
    - Events are redacted before storage, so data is returned as stored.
    - The query is a closed schema: unknown or repeated parameters are 400 (AP-06); an over-max limit is 400, never capped (API-EC-28).
    - Non-application errors are 500; only dependency failures are 503 and a request deadline is 504.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

const ListFilterName = "audit_events"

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
	req, err := parsePage(r)
	if err != nil {
		return fail(w, r, instrument.Originate("validation", err))
	}
	found, err := h.svc.ListByTenant(r.Context(), subject.TenantID, req.LastID, req.Limit+1)
	if err != nil {
		return fail(w, r, err)
	}
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, contracts.ListSortKey, found[len(found)-1].ID)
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

func queryError(name, detail string) error {
	return sharedErrors.NewValidationError(contracts.MsgInvalidQuery,
		sharedErrors.ProblemFieldError{Pointer: contracts.QueryPointerPrefix + name, Detail: detail, Rule: contracts.RuleClosedSchema})
}

func closedQuery(values url.Values) error {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(contracts.ListQueryParams, name) {
			return queryError(name, contracts.MsgUnknownParam)
		}
		if len(values[name]) != 1 {
			return queryError(name, contracts.MsgRepeatedParam)
		}
	}
	return nil
}

func parsePage(r *http.Request) (req middleware.PageRequest, err error) {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleSchema, Op: contracts.OpFromAPI, MinDepth: instrument.D2}
	err = instrument.WrapRole(r.Context(), spec, func(context.Context) (vErr error) {
		req, vErr = pageRequest(r)
		return vErr
	})
	return req, err
}

func pageRequest(r *http.Request) (middleware.PageRequest, error) {
	if err := closedQuery(r.URL.Query()); err != nil {
		return middleware.PageRequest{}, err
	}
	req, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(ListFilterName))
	if err != nil {
		return req, err
	}
	if req.LastID != "" && req.SortKey != contracts.ListSortKey {
		return req, sharedErrors.NewCursorInvalidError(contracts.MsgCursorSortKey)
	}
	return req, nil
}

func problem(r *http.Request, err error) *sharedErrors.ApplicationError {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	var port *kernel.PortError
	switch {
	case errors.Is(err, contracts.ErrCursorNotFound):
		return sharedErrors.NewCursorInvalidError(contracts.MsgCursorNotFound)
	case errors.Is(r.Context().Err(), context.DeadlineExceeded):
		return sharedErrors.NewDeadlineExceededError(contracts.MsgDeadline)
	case errors.As(err, &port) && port.Kind == kernel.PortErrorUnavailable:
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgStoreUnavailable)
	}
	return sharedErrors.NewInternalError(contracts.MsgInternal)
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	middleware.WriteApplicationProblem(w, r, problem(r, err))
	return err
}
