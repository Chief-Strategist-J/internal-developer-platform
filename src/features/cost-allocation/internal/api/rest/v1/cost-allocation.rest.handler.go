/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION REST HANDLER (V.3 role 02, API Guardrails 1-4, 6)

1. Purpose:
   - Ingests transport headers, parses a closed-schema body, calls the service port inside a span and answers with the
     canonical envelope (success, statusCode, data|error, meta):
       POST /api/v1/cost-allocation/runs                run an allocation from a stored-input snapshot (201)
       GET  /api/v1/cost-allocation/runs/{id}           read a run with its inputs and result (200)
       POST /api/v1/cost-allocation/runs/{id}:replay    recompute and compare result hashes, CA-02 (200)
       POST /api/v1/cost-allocation/runs/{id}:publish   publish a reconciled statement, CA-01/08/11 (200)
2. Invariants:
   - Unknown JSON fields are rejected (additionalProperties: false); application errors map once to status and code.
   - The handler span records the outcome and reject reason so a rejected request explains itself in the trace.
   - traceparent, x-request-id and x-correlation-id are echoed on every response.
   - Zero inline comments below this header.
*/

package restv1

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"

	"go.opentelemetry.io/otel/attribute"
)

type CostAllocationHandler struct {
	svc contracts.CostAllocationServicePort
}

func NewCostAllocationHandler(svc contracts.CostAllocationServicePort) *CostAllocationHandler {
	return &CostAllocationHandler{svc: svc}
}

func mapPathToRunAction(path string) (runID, action string) {
	tail := strings.TrimPrefix(path, constants.EndpointCostAllocationRunsPrefix)
	if index := strings.LastIndex(tail, ":"); index >= 0 {
		return tail[:index], tail[index+1:]
	}
	return tail, ""
}

func (h *CostAllocationHandler) HandleCreateRun(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = observability.WithSpan(r.Context(), "cost_allocation.api.create_run", func(ctx context.Context) error {
		var input contracts.AllocationInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			return writeFailure(ctx, w, r, failureSpec{err: err, code: code, status: status})
		}
		allocation, err := h.svc.RunAllocation(ctx, input)
		if err != nil {
			return writeFailure(ctx, w, r, failureSpec{err: err})
		}
		writeSuccess(ctx, w, r, http.StatusCreated, allocation)
		return nil
	})
}

type pagedCostService interface {
	ListPublishedLinesPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.StatementLine, error)
}

func (h *CostAllocationHandler) HandleListLines(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	_ = observability.WithSpan(r.Context(), "cost_allocation.api.list_lines", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			return writeFailure(ctx, w, r, failureSpec{err: err})
		}
		tenantID := middleware.GetSubjectFromContext(r.Context()).TenantID
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			return writeFailure(ctx, w, r, failureSpec{err: pErr})
		}
		var lines []contracts.StatementLine
		var err error
		if p, ok := h.svc.(pagedCostService); ok {
			lines, err = p.ListPublishedLinesPage(ctx, tenantID, pageReq.LastID, pageReq.Limit+1)
		} else {
			lines, err = h.svc.ListPublishedLines(ctx, tenantID)
		}
		if err != nil {
			return writeFailure(ctx, w, r, failureSpec{err: err})
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, lines, func(l contracts.StatementLine) string { return l.ServiceID + ":" + l.InvoiceMonth })
		writeSuccess(ctx, w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func (h *CostAllocationHandler) HandleRunSubresource(w http.ResponseWriter, r *http.Request) {
	instrument.RecordRoute(r)
	runID, action := mapPathToRunAction(r.URL.Path)
	_ = observability.WithSpan(r.Context(), "cost_allocation.api.run_"+actionName(action, r.Method), func(ctx context.Context) error {
		observability.AnnotateSpan(ctx, attribute.String("cost.action", actionName(action, r.Method)))
		switch {
		case r.Method == http.MethodGet && action == "":
			run, err := h.svc.GetRun(ctx, runID)
			return finish(ctx, w, r, run, err)
		case r.Method == http.MethodPost && action == "replay":
			report, err := h.svc.ReplayRun(ctx, runID)
			return finish(ctx, w, r, report, err)
		case r.Method == http.MethodPost && action == "publish":
			allocation, err := h.svc.PublishStatement(ctx, runID)
			return finish(ctx, w, r, allocation, err)
		}
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPost)
		return nil
	})
}

func actionName(action, method string) string {
	if action == "" {
		return strings.ToLower(method)
	}
	return action
}

func finish[T any](ctx context.Context, w http.ResponseWriter, r *http.Request, value T, err error) error {
	if err != nil {
		return writeFailure(ctx, w, r, failureSpec{err: err})
	}
	writeSuccess(ctx, w, r, http.StatusOK, value)
	return nil
}

func writeSuccess[T any](ctx context.Context, w http.ResponseWriter, r *http.Request, status int, data T) {
	observability.AnnotateSpan(ctx, attribute.String("cost.outcome", "ok"), attribute.Int("http.response.status_code", status))
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

type failureSpec struct {
	err    error
	code   string
	status int
}

func writeFailure(ctx context.Context, w http.ResponseWriter, r *http.Request, spec failureSpec) error {
	var appErr *errors.ApplicationError
	if !stderrors.As(spec.err, &appErr) {
		appErr = errors.NewInternalError("internal error", spec.err)
	}
	status, code := spec.status, spec.code
	if status == 0 {
		status = appErr.StatusCode
	}
	if code == "" {
		code = appErr.CanonicalCode
	}
	message := appErr.Message
	if spec.status != 0 {
		message = spec.err.Error()
	}
	observability.RecordError(observability.CurrentSpan(ctx), spec.err)
	observability.AnnotateSpan(ctx, attribute.String("cost.outcome", "rejected"), attribute.Int("http.response.status_code", status),
		attribute.String("cost.reject_reason", message))
	middleware.WriteProblem(w, r, status, code, message)
	return spec.err
}
