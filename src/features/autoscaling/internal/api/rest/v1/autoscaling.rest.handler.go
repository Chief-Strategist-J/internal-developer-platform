/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOSCALING REST HANDLER (V.3 role 02, API Guardrails 1-4, 6)

1. Purpose:
   - POST /api/v1/autoscaling/plans:evaluate ingests transport headers, parses a closed-schema body,
     takes the tenant from middleware-verified headers only, calls the service port inside a span,
     and answers with the canonical envelope (success, statusCode, data|error, meta).
2. Invariants:
   - Unknown JSON fields are rejected (additionalProperties: false).
   - The tenant never comes from the body (P1-2); traceparent, x-request-id and x-correlation-id are echoed.
   - A rule violation is a 200 with allowed=false; only malformed input is a 4xx.
   - The handler span records the outcome (allowed, denied, invalid_payload, validation_failed), the HTTP status
     and the reject reason so a rejected request explains itself in the trace.
   - Zero inline comments below this header.
*/

package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/autoscaling/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/utils"

	"go.opentelemetry.io/otel/attribute"
)

type AutoscalingHandler struct {
	svc contracts.AutoscalingServicePort
}

func NewAutoscalingHandler(svc contracts.AutoscalingServicePort) *AutoscalingHandler {
	return &AutoscalingHandler{svc: svc}
}

func (h *AutoscalingHandler) HandleEvaluatePlan(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = instrument.Span(r.Context(), "autoscaling.api.evaluate_plan", func(ctx context.Context) error {
		observability.AnnotateSpan(ctx, attribute.Bool("autoscaling.tenant_header_present", meta.TenantID != ""))
		return h.evaluatePlan(ctx, w, r, meta)
	}, attribute.String("app.feature", "autoscaling"), attribute.String("app.role", "handler"))
}

func (h *AutoscalingHandler) evaluatePlan(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata) error {
	var input contracts.EvaluatePlanInput
	var status int
	var code, detail string
	spec := instrument.RoleSpanSpec{Feature: "autoscaling", Role: "schema", Op: "from_api", MinDepth: instrument.D2}
	err := instrument.WrapRole(ctx, spec, func(context.Context) error {
		var decodeErr error
		input, status, code, decodeErr = mapRequestToInput(r, meta)
		if decodeErr != nil {
			detail = decodeErr.Error()
		}
		return instrument.FromExternal(decodeErr)
	})
	if err != nil {
		annotateOutcome(ctx, "invalid_payload", status, err)
		middleware.WriteProblem(w, r, status, code, detail)
		return err
	}
	evaluation, err := h.svc.EvaluatePlan(ctx, input)
	if err != nil {
		annotateOutcome(ctx, "validation_failed", http.StatusUnprocessableEntity, err)
		middleware.WriteProblem(w, r, http.StatusUnprocessableEntity, constants.ErrCodeValidationFailed, err.Error())
		return err
	}
	annotateOutcome(ctx, evaluationOutcome(evaluation), http.StatusOK, nil)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, evaluation)
	return nil
}

func evaluationOutcome(evaluation contracts.Evaluation) string {
	if evaluation.Allowed {
		return "allowed"
	}
	return "denied"
}

func annotateOutcome(ctx context.Context, outcome string, status int, cause error) {
	attrs := []attribute.KeyValue{
		attribute.String("autoscaling.outcome", outcome),
		attribute.Int("http.response.status_code", status),
	}
	if cause != nil {
		attrs = append(attrs, attribute.String("autoscaling.reject_reason", cause.Error()))
	}
	observability.AnnotateSpan(ctx, attrs...)
}

func mapRequestToInput(r *http.Request, meta utils.IngressMetadata) (contracts.EvaluatePlanInput, int, string, error) {
	var input contracts.EvaluatePlanInput
	if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
		if code == "VALIDATION_FAILED" {
			code = constants.ErrCodeInvalidPayload
		}
		return contracts.EvaluatePlanInput{}, status, code, err
	}
	input.Plan.TenantID = meta.TenantID
	return input, 0, "", nil
}
