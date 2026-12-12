/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY REST HANDLER (V.3 role 02)

 1. Role:
    - Log search and trace retrieval.
 2. Invariants:
    - Tenant comes from the verified token only.
    - The cursor is signed and bound to tenant and filters; it carries the oldest timestamp already returned.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

const spanPrefix = contracts.FeatureName + ".api."

type ObservabilityPort interface {
	SearchLogs(ctx context.Context, q contracts.LogQuery) ([]contracts.LogRecord, error)
	GetTrace(ctx context.Context, tenantID, traceID string) (contracts.Trace, error)
}

type ObservabilityHandler struct {
	svc         ObservabilityPort
	maxLookback time.Duration
}

func NewObservabilityHandler(svc ObservabilityPort, maxLookback time.Duration) *ObservabilityHandler {
	return &ObservabilityHandler{svc: svc, maxLookback: maxLookback}
}

func tenantOf(r *http.Request) (string, error) {
	subject := middleware.GetSubjectFromContext(r.Context())
	if subject == nil || subject.TenantID == "" {
		return "", instrument.Originate("rejected", sharedErrors.NewUnauthorizedError("missing subject"))
	}
	return subject.TenantID, nil
}

func problem(err error) *sharedErrors.ApplicationError {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	switch {
	case stderrors.Is(err, contracts.ErrInvalid):
		return sharedErrors.NewValidationError("observability query is invalid")
	case stderrors.Is(err, contracts.ErrNotFound):
		return sharedErrors.NewNotFoundError("trace not found")
	case stderrors.Is(err, contracts.ErrUnavailable):
		return sharedErrors.NewDownstreamUnavailableError("telemetry store unavailable")
	}
	return sharedErrors.NewInternalError("observability request failed", err)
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
	var pairs []string
	for name := range values {
		if name != "cursor" && name != "limit" {
			pairs = append(pairs, name+"="+values.Get(name))
		}
	}
	return middleware.BuildFilterHash(pairs...)
}

func (h *ObservabilityHandler) logQuery(r *http.Request) (contracts.LogQuery, middleware.PageRequest, error) {
	values := r.URL.Query()
	page, err := middleware.ParsePageRequest(r, filterHash(values))
	if err != nil {
		return contracts.LogQuery{}, page, instrument.Originate("validation", err)
	}
	if nanos, err := strconv.ParseInt(page.LastID, 10, 64); err == nil {
		values.Set("to", time.Unix(0, nanos).UTC().Format(time.RFC3339Nano))
	}
	q, err := contracts.FromQuery(values, time.Now(), h.maxLookback)
	if err != nil {
		return q, page, instrument.Originate("validation", err)
	}
	q.TenantID, err = tenantOf(r)
	q.Limit = page.Limit
	return q, page, err
}

func (h *ObservabilityHandler) searchLogs(w http.ResponseWriter, r *http.Request) error {
	q, page, err := h.logQuery(r)
	if err != nil {
		return fail(w, r, err)
	}
	q.Limit++
	found, err := h.svc.SearchLogs(r.Context(), q)
	if err != nil {
		return fail(w, r, err)
	}
	meta := &types.PageMeta{HasMore: len(found) > page.Limit}
	if meta.HasMore {
		found = found[:page.Limit]
		oldest := strconv.FormatInt(found[len(found)-1].UnixNanos, 10)
		meta.NextCursor = middleware.EncodeCursor(page.Tenant, page.FilterHash, page.SortKey, oldest)
	}
	middleware.WriteSuccessEnvelope(w, middleware.WithPageMeta(r, meta), http.StatusOK, contracts.ToLogViews(found))
	return nil
}

func (h *ObservabilityHandler) getTrace(w http.ResponseWriter, r *http.Request) error {
	tenant, err := tenantOf(r)
	if err != nil {
		return fail(w, r, err)
	}
	trace, err := h.svc.GetTrace(r.Context(), tenant, r.PathValue("traceId"))
	if err != nil {
		return fail(w, r, err)
	}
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
