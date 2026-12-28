/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY REST HANDLER (V.3 role 02)

 1. Role:
    - Log search and trace retrieval.
 2. Invariants:
    - Tenant comes from the verified token only and is checked before any query validation (AP-35).
    - The query is a closed schema: unknown or repeated parameters, an over-max limit and a bad cursor are 400, never capped or ignored.
    - The cursor is signed and bound to tenant and filters; it carries the fixed window and the (timestamp, key) position of the last row.
    - Store failures map by PortError kind; a deadline is 504; vendor text never reaches the body. Success is Cache-Control: no-store.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

const (
	spanPrefix      = contracts.FeatureName + ".api."
	tracePathParam  = "traceId"
	ruleLimitBounds = "AP-50"
)

type ObservabilityPort interface {
	SearchLogs(ctx context.Context, q contracts.LogQuery) (contracts.LogPage, error)
	GetTrace(ctx context.Context, tenantID, traceID string) (contracts.Trace, error)
}

type ObservabilityHandler struct {
	svc    ObservabilityPort
	limits contracts.Limits
	now    func() time.Time
}

func NewObservabilityHandler(svc ObservabilityPort, limits contracts.Limits) *ObservabilityHandler {
	return &ObservabilityHandler{svc: svc, limits: limits, now: time.Now}
}

func tenantOf(r *http.Request) (string, error) {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil || subject.TenantID == "" {
		return "", instrument.Originate("rejected", sharedErrors.NewUnauthorizedError(contracts.MsgMissingSubject))
	}
	return subject.TenantID, nil
}

func invalidProblem(bad *contracts.InvalidError, message string) *sharedErrors.ApplicationError {
	fields := make([]sharedErrors.ProblemFieldError, 0, len(bad.Issues))
	for _, issue := range bad.Issues {
		fields = append(fields, sharedErrors.ProblemFieldError{Pointer: issue.Pointer, Detail: issue.Detail, Rule: issue.Rule})
	}
	return sharedErrors.NewValidationError(message, fields...)
}

func portProblem(port *kernel.PortError) *sharedErrors.ApplicationError {
	switch port.Kind {
	case kernel.PortErrorThrottled:
		return sharedErrors.NewDownstreamRateLimitedError(contracts.MsgStoreThrottled)
	case kernel.PortErrorUnavailable, kernel.PortErrorCredential, kernel.PortErrorUnknown:
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgStoreUnavailable)
	}
	return sharedErrors.NewInternalError(contracts.MsgInternal)
}

func problem(err error) *sharedErrors.ApplicationError {
	var bad *contracts.InvalidError
	var port *kernel.PortError
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	switch {
	case stderrors.As(err, &bad):
		return invalidProblem(bad, contracts.MsgInvalidQuery)
	case stderrors.Is(err, contracts.ErrCursor):
		return sharedErrors.NewCursorInvalidError(contracts.MsgCursorInvalid)
	case stderrors.Is(err, contracts.ErrNotFound):
		return sharedErrors.NewNotFoundError(contracts.MsgTraceNotFound)
	case stderrors.Is(err, contracts.ErrDisabled):
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgSwitchedOff)
	case stderrors.Is(err, context.DeadlineExceeded):
		return sharedErrors.NewDeadlineExceededError(contracts.MsgDeadline)
	case stderrors.As(err, &port):
		return portProblem(port)
	}
	return sharedErrors.NewInternalError(contracts.MsgInternal)
}

func fail(w http.ResponseWriter, r *http.Request, err error) error {
	appErr := problem(err)
	level := observability.LogLevelWarn
	if appErr.StatusCode >= http.StatusInternalServerError {
		level = observability.LogLevelError
	}
	instrument.Log(r.Context(), level, "observability request failed", observability.Field{Key: "code", Value: appErr.CanonicalCode})
	middleware.WriteApplicationProblem(w, r, appErr)
	return err
}

func filterHash(values url.Values) string {
	pairs := []string{"service=" + values.Get("service"), "level=" + values.Get("level"), "traceId=" + values.Get("traceId"), "q=" + values.Get("q")}
	return middleware.BuildFilterHash(pairs...)
}

func pageError(err error) error {
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.CanonicalCode != "VALIDATION_FAILED" || len(appErr.Fields) > 0 {
		return err
	}
	return sharedErrors.NewValidationError(contracts.MsgInvalidQuery,
		sharedErrors.ProblemFieldError{Pointer: contracts.QueryPointerPrefix + contracts.QueryParamLimit, Detail: contracts.MsgInvalidLimit, Rule: ruleLimitBounds})
}

func (h *ObservabilityHandler) position(r *http.Request, values url.Values) (middleware.PageRequest, *contracts.LogPosition, error) {
	page, err := middleware.ParsePageRequest(r, filterHash(values))
	if err != nil {
		return page, nil, pageError(err)
	}
	if page.LastID == "" {
		return page, nil, nil
	}
	pos, err := contracts.ParseLogPosition(page.LastID)
	if err != nil || page.SortKey != contracts.ListSortKey {
		return page, nil, contracts.ErrCursor
	}
	return page, &pos, nil
}

func (h *ObservabilityHandler) logQuery(r *http.Request) (contracts.LogQuery, middleware.PageRequest, error) {
	tenant, err := tenantOf(r)
	if err != nil {
		return contracts.LogQuery{}, middleware.PageRequest{}, err
	}
	values := r.URL.Query()
	if bad := contracts.ClosedQuery(values, contracts.LogQueryParams()); bad != nil {
		return contracts.LogQuery{}, middleware.PageRequest{}, bad
	}
	page, after, err := h.position(r, values)
	if err != nil {
		return contracts.LogQuery{}, page, err
	}
	q, err := contracts.FromQuery(values, h.now(), h.limits, after)
	q.TenantID, q.Limit = tenant, page.Limit
	return q, page, err
}

func fromAPI(ctx context.Context, parse func() error) error {
	return instrument.Span(ctx, contracts.FeatureName+".schema.from_api", func(ctx context.Context) error {
		err := instrument.Originate("validation", parse())
		outcome := "valid"
		if err != nil {
			outcome = "invalid"
		}
		instrument.AddEvent(ctx, "validation.result", attribute.String("outcome", outcome))
		return err
	})
}

func (h *ObservabilityHandler) searchLogs(w http.ResponseWriter, r *http.Request) error {
	var q contracts.LogQuery
	var page middleware.PageRequest
	err := fromAPI(r.Context(), func() (e error) {
		q, page, e = h.logQuery(r)
		return
	})
	if err != nil {
		return fail(w, r, err)
	}
	found, err := h.svc.SearchLogs(r.Context(), q)
	if err != nil {
		return fail(w, r, err)
	}
	meta := &types.PageMeta{HasMore: found.Next != nil}
	if meta.HasMore {
		meta.NextCursor = middleware.EncodeCursor(page.Tenant, page.FilterHash, contracts.ListSortKey, found.Next.Encode())
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, meta), http.StatusOK, contracts.ToLogViews(found.Records))
	return nil
}

func (h *ObservabilityHandler) traceRequest(r *http.Request) (string, string, error) {
	tenant, err := tenantOf(r)
	if err != nil {
		return "", "", err
	}
	if bad := contracts.ClosedQuery(r.URL.Query(), nil); bad != nil {
		return "", "", bad
	}
	traceID := r.PathValue(tracePathParam)
	if !contracts.ValidTraceID(traceID) {
		return "", "", contracts.PathIssue(tracePathParam, "traceId must be 32 lower-case hex characters")
	}
	return tenant, traceID, nil
}

func (h *ObservabilityHandler) getTrace(w http.ResponseWriter, r *http.Request) error {
	var tenant, traceID string
	err := fromAPI(r.Context(), func() (e error) {
		tenant, traceID, e = h.traceRequest(r)
		return
	})
	if err != nil {
		return fail(w, r, err)
	}
	trace, err := h.svc.GetTrace(r.Context(), tenant, traceID)
	if err != nil {
		return fail(w, r, err)
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, contracts.ToTraceView(trace))
	return nil
}

func (h *ObservabilityHandler) HandleSearchLogs(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"search_logs.handler", func(ctx context.Context) error {
		return h.searchLogs(w, r.WithContext(ctx))
	})
}

func (h *ObservabilityHandler) HandleGetTrace(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), spanPrefix+"get_trace.handler", func(ctx context.Context) error {
		return h.getTrace(w, r.WithContext(ctx))
	})
}
