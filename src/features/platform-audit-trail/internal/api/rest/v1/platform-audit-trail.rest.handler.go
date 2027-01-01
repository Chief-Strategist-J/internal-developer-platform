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
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

const ListFilterName = "audit_events"

type AuditPort interface {
	List(ctx context.Context, q contracts.ListQuery) ([]contracts.AuditEvent, error)
	Summarize(ctx context.Context, tenantID string, hideSensitive bool) (contracts.Summary, error)
	Retention(ctx context.Context, tenantID string) (contracts.RetentionSetting, error)
	SetRetention(ctx context.Context, actorID string, previous, next contracts.RetentionSetting) error
	Export(ctx context.Context, actorID string, q contracts.ListQuery, format string) ([]contracts.AuditEvent, error)
}

type SensitiveAccess func(ctx context.Context, subject *authz.SubjectContext) bool

type AuditHandler struct {
	svc       AuditPort
	sensitive SensitiveAccess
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

func viewEvent(ev contracts.AuditEvent) eventView {
	return eventView{
		ID: ev.ID, Type: ev.Type, Source: ev.Source, Subject: ev.Subject, Time: ev.Time, Tier: ev.Tier,
		CorrelationID: ev.CorrelationID, Redacted: ev.Redacted, Data: ev.Data,
	}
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
	found, err := h.svc.List(r.Context(), h.listQuery(r, subject, req))
	if err != nil {
		return fail(w, r, err)
	}
	page := &types.PageMeta{HasMore: len(found) > req.Limit}
	if page.HasMore {
		found = found[:req.Limit]
		page.NextCursor = middleware.EncodeCursor(req.Tenant, req.FilterHash, sortKey(r.URL.Query()), found[len(found)-1].ID)
	}
	views := make([]eventView, 0, len(found))
	for _, ev := range found {
		views = append(views, viewEvent(ev))
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, page), http.StatusOK, views)
	return nil
}

func (h *AuditHandler) hidesSensitive(ctx context.Context, subject *authz.SubjectContext) bool {
	return h.sensitive == nil || !h.sensitive(ctx, subject)
}

func (h *AuditHandler) listQuery(r *http.Request, subject *authz.SubjectContext, req middleware.PageRequest) contracts.ListQuery {
	values := r.URL.Query()
	return contracts.ListQuery{
		TenantID: subject.TenantID, AfterID: req.LastID, Limit: req.Limit + 1,
		Category:      values.Get(contracts.QueryParamCategory),
		SensitiveOnly: values.Get(contracts.QueryParamSensitive) == contracts.QueryValueTrue,
		HideSensitive: h.hidesSensitive(r.Context(), subject),
		Descending:    values.Get(contracts.QueryParamOrder) == contracts.OrderDesc,
	}
}

func sortKey(values url.Values) string {
	if values.Get(contracts.QueryParamOrder) == contracts.OrderDesc {
		return contracts.ListSortKeyDesc
	}
	return contracts.ListSortKey
}

func filterHash(values url.Values) string {
	pairs := []string{ListFilterName}
	for _, name := range []string{contracts.QueryParamCategory, contracts.QueryParamSensitive} {
		if values.Has(name) {
			pairs = append(pairs, name+"="+values.Get(name))
		}
	}
	return middleware.BuildFilterHash(pairs...)
}

func validFilters(values url.Values) error {
	if values.Has(contracts.QueryParamCategory) && !slices.Contains(contracts.Categories, values.Get(contracts.QueryParamCategory)) {
		return queryError(contracts.QueryParamCategory, contracts.MsgInvalidCategory)
	}
	if values.Has(contracts.QueryParamSensitive) && values.Get(contracts.QueryParamSensitive) != contracts.QueryValueTrue {
		return queryError(contracts.QueryParamSensitive, contracts.MsgInvalidSensitive)
	}
	if order := values.Get(contracts.QueryParamOrder); values.Has(contracts.QueryParamOrder) && order != contracts.OrderAsc && order != contracts.OrderDesc {
		return queryError(contracts.QueryParamOrder, contracts.MsgInvalidOrder)
	}
	return nil
}

func queryError(name, detail string) error {
	return sharedErrors.NewValidationError(contracts.MsgInvalidQuery,
		sharedErrors.ProblemFieldError{Pointer: contracts.QueryPointerPrefix + name, Detail: detail, Rule: contracts.RuleClosedSchema})
}

func closedQuery(values url.Values, allowed []string) error {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(allowed, name) {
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
	if err := closedQuery(r.URL.Query(), contracts.ListQueryParams); err != nil {
		return middleware.PageRequest{}, err
	}
	if err := validFilters(r.URL.Query()); err != nil {
		return middleware.PageRequest{}, err
	}
	req, err := middleware.ParsePageRequest(r, filterHash(r.URL.Query()))
	if err != nil {
		return req, err
	}
	if req.LastID != "" && req.SortKey != sortKey(r.URL.Query()) {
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
	case errors.Is(err, contracts.ErrRetentionStale):
		return sharedErrors.NewPreconditionFailedError(contracts.MsgRetentionStale)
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
