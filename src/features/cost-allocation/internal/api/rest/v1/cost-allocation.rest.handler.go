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
	"encoding/json"
	stderrors "errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
	"internal-developer-platform/src/shared/utils"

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
	meta := middleware.ExtractIngressMetadata(r)
	_ = observability.WithSpan(r.Context(), "cost_allocation.api.create_run", func(ctx context.Context) error {
		var input contracts.AllocationInput
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			return writeFailure(ctx, w, meta, errors.NewValidationError(err.Error()), constants.ErrCodeInvalidPayload, http.StatusBadRequest)
		}
		allocation, err := h.svc.RunAllocation(ctx, input)
		if err != nil {
			return writeFailure(ctx, w, meta, err, "", 0)
		}
		writeSuccess(ctx, w, meta, http.StatusCreated, allocation)
		return nil
	})
}

func (h *CostAllocationHandler) HandleRunSubresource(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	runID, action := mapPathToRunAction(r.URL.Path)
	_ = observability.WithSpan(r.Context(), "cost_allocation.api.run_"+actionName(action, r.Method), func(ctx context.Context) error {
		observability.AnnotateSpan(ctx, attribute.String("cost.action", actionName(action, r.Method)))
		switch {
		case r.Method == http.MethodGet && action == "":
			run, err := h.svc.GetRun(ctx, runID)
			return finish(ctx, w, meta, run, err)
		case r.Method == http.MethodPost && action == "replay":
			report, err := h.svc.ReplayRun(ctx, runID)
			return finish(ctx, w, meta, report, err)
		case r.Method == http.MethodPost && action == "publish":
			allocation, err := h.svc.PublishStatement(ctx, runID)
			return finish(ctx, w, meta, allocation, err)
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
		return nil
	})
}

func actionName(action, method string) string {
	if action == "" {
		return strings.ToLower(method)
	}
	return action
}

func finish[T any](ctx context.Context, w http.ResponseWriter, meta utils.IngressMetadata, value T, err error) error {
	if err != nil {
		return writeFailure(ctx, w, meta, err, "", 0)
	}
	writeSuccess(ctx, w, meta, http.StatusOK, value)
	return nil
}

func writeEchoHeaders(w http.ResponseWriter, meta utils.IngressMetadata) {
	w.Header().Set(constants.HeaderContentType, constants.ContentTypeJSON)
	w.Header().Set(constants.HeaderTraceparent, meta.Traceparent)
	w.Header().Set(constants.HeaderXRequestID, meta.RequestID)
	w.Header().Set(constants.HeaderXCorrelationID, meta.CorrelationID)
}

func writeSuccess[T any](ctx context.Context, w http.ResponseWriter, meta utils.IngressMetadata, status int, data T) {
	observability.AnnotateSpan(ctx, attribute.String("cost.outcome", "ok"), attribute.Int("http.response.status_code", status))
	writeEchoHeaders(w, meta)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{Success: true, StatusCode: status, Data: data, Meta: utils.BuildResponseMeta(meta)})
}

func writeFailure(ctx context.Context, w http.ResponseWriter, meta utils.IngressMetadata, err error, code string, status int) error {
	var appErr *errors.ApplicationError
	if !stderrors.As(err, &appErr) {
		appErr = errors.NewInternalError("internal error", err)
	}
	if status == 0 {
		status = appErr.StatusCode
	}
	if code == "" {
		code = appErr.CanonicalCode
	}
	observability.AnnotateSpan(ctx, attribute.String("cost.outcome", "rejected"), attribute.Int("http.response.status_code", status),
		attribute.String("cost.reject_reason", appErr.Message))
	writeEchoHeaders(w, meta)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{Success: false, StatusCode: status,
		Error: &types.ResponseError{Code: code, Message: appErr.Message, Retryable: appErr.Retryable}, Meta: utils.BuildResponseMeta(meta)})
	return err
}
