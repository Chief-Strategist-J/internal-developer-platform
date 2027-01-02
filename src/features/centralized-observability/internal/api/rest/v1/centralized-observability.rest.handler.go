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
	"encoding/json"
	stderrors "errors"
	"fmt"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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

type OperationsHandler struct {
	privateRanges []string
	svc           *service.OperationsService
	tenantAdmin   func(context.Context) bool
}

func NewOperationsHandler(svc *service.OperationsService) *OperationsHandler {
	return &OperationsHandler{svc: svc}
}

type opsCall func(ctx context.Context, tenantID, actorID string) (any, error)

func opsReply(w http.ResponseWriter, r *http.Request, status int, call opsCall) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	var actorID string
	if subject := middleware.GetSubjectFromContext(r.Context()); subject != nil {
		actorID = subject.ID
	}
	out, err := call(r.Context(), tenantID, actorID)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	opsWrite(w, r, status, out)
}

func opsWrite(w http.ResponseWriter, r *http.Request, status int, out any) {
	switch v := out.(type) {
	case nil:
		w.WriteHeader(status)
	case contracts.SavedView:
		if status == http.StatusCreated {
			w.Header().Set("Location", contracts.RouteOverviewViews+"/"+v.ID)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, status, v, v.Version)
	case contracts.ProbeRegion:
		w.Header().Set("Location", contracts.RouteProbeRegions+"/"+v.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, status, v, v.Version)
	case contracts.StatusPage:
		w.Header().Set("Location", contracts.RouteStatusPages+"/"+v.ID)
		middleware.WriteVersionedSuccessEnvelope(w, r, status, v, v.Version)
	case contracts.ShareLink:
		w.Header().Set("Location", r.URL.Path+"/"+v.ID)
		middleware.WriteSuccessEnvelope(w, r, status, v)
	case contracts.Resource:
		if status == http.StatusCreated || status == http.StatusAccepted {
			w.Header().Set("Location", opsLocation(r, v))
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, status, v, v.Version)
	default:
		middleware.WriteSuccessEnvelope(w, r, status, out)
	}
}

func opsLocation(r *http.Request, res contracts.Resource) string {
	switch res.Kind {
	case contracts.KindInvestigation:
		return contracts.RouteOpsInvestigations + "/" + res.ID
	case contracts.KindLogSource:
		return contracts.RouteOpsLogSources + "/" + res.ID
	case contracts.KindHealthCheck:
		return contracts.RouteOpsChecks + "/" + res.ID
	}
	return r.URL.Path + "?planId=" + res.ID
}

func opsVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw, ok := opsETag(w, r)
	if !ok {
		return 0, false
	}
	version, err := strconv.ParseInt(strings.Trim(raw, `"`), 10, 64)
	if err != nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale))
		return 0, false
	}
	return version, true
}

func opsETag(w http.ResponseWriter, r *http.Request) (string, bool) {
	raw := r.Header.Get(constants.HeaderIfMatch)
	if raw == "" {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewPreconditionRequiredError(contracts.MsgIfMatchRequired))
	}
	return raw, raw != ""
}

func (h *OperationsHandler) get(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, _ string) (any, error) {
			return h.svc.Get(ctx, tenantID, kind, r.PathValue("id"))
		})
	}
}

func opsPage[T any](w http.ResponseWriter, r *http.Request, key func(T) string, fetch func(ctx context.Context, tenantID, afterID string, limit int) ([]T, error)) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(r.URL.Path))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	items, err := fetch(r.Context(), tenantID, page.LastID, page.Limit+1)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, page, items, key)
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func (h *OperationsHandler) list(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		opsPage(w, r, func(res contracts.Resource) string { return res.ID }, func(ctx context.Context, tenantID, after string, limit int) ([]contracts.Resource, error) {
			return h.svc.List(ctx, tenantID, contracts.ResourceQuery{Kind: kind, AfterID: after, Limit: limit})
		})
	}
}

func (h *OperationsHandler) remove(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version, ok := opsVersion(w, r)
		if !ok {
			return
		}
		opsReply(w, r, http.StatusNoContent, func(ctx context.Context, tenantID, actorID string) (any, error) {
			return nil, h.svc.Delete(ctx, service.Actor{TenantID: tenantID, ActorID: actorID}, kind, r.PathValue("id"), version)
		})
	}
}

func opsBody[T any](status int, run func(ctx context.Context, r *http.Request, tenantID, actorID string, in T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if !monitoringBody(w, r, &in) {
			return
		}
		opsReply(w, r, status, func(ctx context.Context, tenantID, actorID string) (any, error) {
			return run(ctx, r, tenantID, actorID, in)
		})
	}
}

func opsPatch[T any](run func(ctx context.Context, r *http.Request, tenantID, actorID string, version int64, in T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version, ok := opsVersion(w, r)
		if !ok {
			return
		}
		opsBody(http.StatusOK, func(ctx context.Context, r *http.Request, tenantID, actorID string, in T) (any, error) {
			return run(ctx, r, tenantID, actorID, version, in)
		})(w, r)
	}
}

func opsRead(run func(ctx context.Context, tenantID, id string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, _ string) (any, error) {
			return run(ctx, tenantID, r.PathValue("id"))
		})
	}
}

func (h *OperationsHandler) results(w http.ResponseWriter, r *http.Request) {
	opsPage(w, r, func(c contracts.CheckResult) string { return c.ID }, func(ctx context.Context, tenantID, before string, limit int) ([]contracts.CheckResult, error) {
		return h.svc.CheckResults(ctx, tenantID, r.PathValue("id"), before, limit)
	})
}

func (h *OperationsHandler) rootCauses(w http.ResponseWriter, r *http.Request) {
	opsPage(w, r, func(c contracts.RootCause) string { return c.InvestigationID }, h.svc.RootCauses)
}

func investigationPart[T any](h *OperationsHandler, key func(T) string, pick func(contracts.InvestigationStatus) []T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		monitoringList(w, r, key, func(ctx context.Context, tenantID string) ([]T, error) {
			_, status, _, err := h.svc.Investigation(ctx, tenantID, r.PathValue("id"))
			return pick(status), err
		})
	}
}

func (h *OperationsHandler) dashboardDelete(w http.ResponseWriter, r *http.Request) {
	opsReply(w, r, http.StatusNoContent, func(ctx context.Context, tenantID, actorID string) (any, error) {
		return nil, h.svc.DeleteDashboard(ctx, tenantID, actorID, r.PathValue("id"), r.URL.Query().Get("planId"))
	})
}

func (h *OperationsHandler) ruleDelete(w http.ResponseWriter, r *http.Request) {
	opsReply(w, r, http.StatusNoContent, func(ctx context.Context, tenantID, actorID string) (any, error) {
		return nil, h.svc.DeleteAlertRule(ctx, tenantID, actorID, r.PathValue("id"), r.URL.Query().Get("planId"))
	})
}

func (h *OperationsHandler) rule(w http.ResponseWriter, r *http.Request) {
	opsReply(w, r, http.StatusOK, func(ctx context.Context, tenantID, _ string) (any, error) {
		rule, etag, err := h.svc.AlertRule(ctx, tenantID, r.PathValue("id"))
		if err == nil {
			w.Header().Set("ETag", etag)
		}
		return rule, err
	})
}

func (h *OperationsHandler) tail(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveObsPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query().Get("query")
	if query == "" {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError("query is required").AtQuery("query"))
		return
	}
	limit := middleware.CurrentAPIConfig().Page.MaxLimit
	next := func(since time.Time) ([]service.LogLineEvent, time.Time, error) {
		return h.svc.TailSince(r.Context(), tenantID, query, since, limit)
	}
	lines, since, err := next(time.Now().UTC())
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	h.streamLogs(w, r, lines, since, next)
}

type logPage func(since time.Time) ([]service.LogLineEvent, time.Time, error)

func (h *OperationsHandler) streamLogs(w http.ResponseWriter, r *http.Request, lines []service.LogLineEvent, since time.Time, next logPage) {
	stream := http.NewResponseController(w)
	_ = stream.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ticker := time.NewTicker(h.svc.Settings().TailInterval)
	defer ticker.Stop()
	for writeLogEvents(w, lines) && stream.Flush() == nil {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		var err error
		if lines, since, err = next(since); err != nil {
			_, _ = fmt.Fprint(w, "event: error\ndata: {}\n\n")
			return
		}
	}
}

func writeLogEvents(w http.ResponseWriter, lines []service.LogLineEvent) bool {
	for _, line := range lines {
		raw, err := json.Marshal(line)
		if err != nil {
			return false
		}
		if _, err = fmt.Fprintf(w, "event: line\ndata: %s\n\n", raw); err != nil {
			return false
		}
	}
	return true
}

// AllowPrivateRanges sets the ranges a tenant address may point into.
func (h *OperationsHandler) AllowPrivateRanges(cidrs []string) { h.privateRanges = cidrs }
