/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK REST HANDLER (V.3 role 02, API v2.0, OB v4.0)

1. Purpose:
   - Exposes HTTP REST ingress for Automated Rollback endpoints with OB v4.0 handler spans,
     D3 sanitized snapshots, Three-Step Failure Invariant logging, and strict JSON validation.
2. Invariants:
   - Never swallows errors without span recording and structured WARN/ERROR logging.
   - Zero inline comments below this header.
*/

package restv1

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

type AutomatedRollbackHandler struct {
	svc *service.AutomatedRollbackService
}

func NewAutomatedRollbackHandler(svc *service.AutomatedRollbackService) *AutomatedRollbackHandler {
	return &AutomatedRollbackHandler{svc: svc}
}

func wrapHandler(r *http.Request, op string, fn func(context.Context) error) error {
	meta := middleware.ExtractIngressMetadata(r)
	ctx := observability.WithTenantID(r.Context(), meta.TenantID)
	spec := instrument.RoleSpanSpec{Feature: "automated-rollback", Role: "handler", Op: op, MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, fn, attribute.String("http.method", r.Method))
}

type decodeErrMeta struct {
	status int
	code   string
}

func failDecode(ctx context.Context, w http.ResponseWriter, r *http.Request, meta decodeErrMeta, err error) error {
	instrument.Log(ctx, observability.LogLevelWarn, "automated rollback strict JSON decode failed",
		observability.String("http.method", r.Method),
		observability.Int("http.status_code", meta.status),
		observability.String("error", err.Error()),
	)
	middleware.WriteProblem(w, r, meta.status, meta.code, err.Error())
	return instrument.NewError(meta.code, err.Error())
}

func failHandler(ctx context.Context, w http.ResponseWriter, r *http.Request, err error, status int) error {
	instrument.Log(ctx, observability.LogLevelWarn, "automated rollback request rejected",
		observability.String("http.method", r.Method),
		observability.Int("http.status_code", status),
		observability.String("error", err.Error()),
	)
	middleware.WriteDomainError(w, r, err, status)
	return err
}

func (h *AutomatedRollbackHandler) HandlePreflight(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "preflight", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var in contracts.PreflightInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if in.TenantID == "" {
			in.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, in.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		instrument.Snapshot(ctx, "handler", instrument.SnapshotField{Key: "service", Value: in.ServiceName, Class: instrument.DataClassInternal})
		dec, err := h.svc.EvaluatePreflight(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, dec)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleSignals(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "signals", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var in contracts.SignalInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if in.TenantID == "" {
			in.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, in.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		instrument.Snapshot(ctx, "handler", instrument.SnapshotField{Key: "service", Value: in.ServiceName, Class: instrument.DataClassInternal})
		dec, err := h.svc.EvaluateSignals(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, dec)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleTriggerRollback(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "trigger_rollback", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var in contracts.TriggerRollbackInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if in.TenantID == "" {
			in.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, in.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		in.CorrelationID = meta.CorrelationID
		instrument.Snapshot(ctx, "handler", instrument.SnapshotField{Key: "service", Value: in.ServiceName, Class: instrument.DataClassInternal})
		ev, err := h.svc.TriggerRollback(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusAccepted, ev)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleListRollbacks(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "list_rollbacks", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		if err := middleware.VerifyPrincipalMatch(r, meta.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		items, err := h.svc.ListRollbacks(ctx, meta.TenantID)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusInternalServerError)
		}
		paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), items, func(e contracts.RollbackEvent) string { return e.PublicID }, middleware.BuildFilterHash("tenantId="+meta.TenantID))
		if pErr != nil {
			return failHandler(ctx, w, r, pErr, http.StatusBadRequest)
		}
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleGetRollback(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "get_rollback", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		if err := middleware.VerifyPrincipalMatch(r, meta.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		pubID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackPrefix))
		ev, err := h.svc.GetRollback(ctx, meta.TenantID, pubID)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusNotFound)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, ev)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleReconcileGit(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "reconcile_git", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		if err := middleware.VerifyPrincipalMatch(r, meta.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		var in contracts.ReconcileGitInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		in.TenantID = meta.TenantID
		in.PublicID = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackPrefix), ":reconcile-git")
		ev, err := h.svc.ReconcileGit(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusConflict)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, ev)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleResetBreaker(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "reset_breaker", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		if err := middleware.VerifyPrincipalMatch(r, meta.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		var in contracts.ResetBreakerInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		in.TenantID = meta.TenantID
		in.ServiceName = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackFreezesPrefix), "/breaker:reset")
		freeze, err := h.svc.ResetBreaker(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusNotFound)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, freeze)
		return nil
	})
}
