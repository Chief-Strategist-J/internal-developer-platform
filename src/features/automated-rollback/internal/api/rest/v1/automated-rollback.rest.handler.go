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
	stderrors "errors"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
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
	instrument.RecordRoute(r)
	return instrument.WrapRole(ctx, spec, fn, attribute.String("http.method", r.Method), attribute.String(instrument.AttrHTTPRoute, r.Pattern))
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
	middleware.WriteDomainError(w, r, err, boundaryStatus(err, status))
	return instrument.Originate(errorKind(status), err)
}

func errorKind(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return errKindDenied
	case status == http.StatusNotFound:
		return "not_found"
	case status == http.StatusConflict || status == http.StatusPreconditionRequired:
		return errKindConflict
	case status >= http.StatusInternalServerError:
		return "internal"
	default:
		return errKindValidation
	}
}

const (
	errKindDenied     = "denied"
	errKindConflict   = "conflict"
	errKindValidation = "validation"
)

func rejected(kind, reason string) error {
	return instrument.NewError(kind, reason)
}

func boundaryStatus(err error, fallback int) int {
	if _, typed := sharederrors.AsApplicationError(err); typed {
		return fallback
	}
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) {
		return fallback
	}
	return http.StatusInternalServerError
}

func principalTenantOr401(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenant, ok := middleware.PrincipalTenant(r)
	if !ok {
		middleware.WriteApplicationProblem(w, r, sharederrors.NewUnauthorizedError("authenticated tenant principal is required"))
	}
	return tenant, ok
}

func (h *AutomatedRollbackHandler) HandlePreflight(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "preflight", func(ctx context.Context) error {
		var in contracts.PreflightInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if in.TenantID == "" {
			in.TenantID, _ = middleware.PrincipalTenant(r)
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
		var in contracts.SignalInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if in.TenantID == "" {
			in.TenantID, _ = middleware.PrincipalTenant(r)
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
			in.TenantID, _ = middleware.PrincipalTenant(r)
		}
		if err := middleware.VerifyPrincipalMatch(r, in.TenantID); err != nil {
			return failHandler(ctx, w, r, err, http.StatusForbidden)
		}
		if in.HeapDumpApprovedBy != "" && !middleware.BindPrincipalActor(w, r, &in.HeapDumpApprovedBy) {
			return rejected(errKindDenied, "actor does not match the verified principal")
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
		tenant, ok := principalTenantOr401(w, r)
		if !ok {
			return rejected(errKindDenied, "authenticated tenant principal is required")
		}
		page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenant))
		if pErr != nil {
			return failHandler(ctx, w, r, pErr, http.StatusBadRequest)
		}
		items, err := h.svc.ListRollbacks(ctx, tenant, page.LastID, page.Limit+1)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusInternalServerError)
		}
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, items, func(e contracts.RollbackEvent) string { return e.PublicID })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandlePreviewRollbackTarget(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "preview_rollback_target", func(ctx context.Context) error {
		tenant, ok := principalTenantOr401(w, r)
		if !ok {
			return rejected(errKindDenied, "authenticated tenant principal is required")
		}
		preview, err := h.svc.PreviewRollbackTarget(ctx, tenant, r.URL.Query().Get(constants.QueryParamDeployRunID))
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, preview)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleGetRollback(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "get_rollback", func(ctx context.Context) error {
		tenant, ok := principalTenantOr401(w, r)
		if !ok {
			return rejected(errKindDenied, "authenticated tenant principal is required")
		}
		pubID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackPrefix))
		ev, err := h.svc.GetRollback(ctx, tenant, pubID)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusNotFound)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, ev, ev.Version)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleReconcileGit(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "reconcile_git", func(ctx context.Context) error {
		tenant, ok := principalTenantOr401(w, r)
		if !ok {
			return rejected(errKindDenied, "authenticated tenant principal is required")
		}
		var in contracts.ReconcileGitInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		in.TenantID = tenant
		in.PublicID = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackPrefix), ":reconcile-git")
		cur, gErr := h.svc.GetRollback(ctx, tenant, in.PublicID)
		if gErr != nil {
			return failHandler(ctx, w, r, gErr, http.StatusNotFound)
		}
		if !middleware.RequireIfMatch(w, r, cur.Version) {
			return rejected(errKindConflict, "If-Match precondition failed")
		}
		in.ExpectedVersion = cur.Version
		ev, err := h.svc.ReconcileGit(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusConflict)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, ev, ev.Version)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleResetBreaker(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "reset_breaker", func(ctx context.Context) error {
		tenant, ok := principalTenantOr401(w, r)
		if !ok {
			return rejected(errKindDenied, "authenticated tenant principal is required")
		}
		var in contracts.ResetBreakerInput
		if status, code, err := middleware.DecodeStrictJSON(r, &in); err != nil {
			return failDecode(ctx, w, r, decodeErrMeta{status: status, code: code}, err)
		}
		if !middleware.BindPrincipalActor(w, r, &in.ApprovedBy) {
			return rejected(errKindDenied, "actor does not match the verified principal")
		}
		in.TenantID = tenant
		in.ServiceName = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackFreezesPrefix), "/breaker:reset")
		cur, gErr := h.svc.GetServiceFreeze(ctx, tenant, in.ServiceName)
		if gErr != nil {
			return failHandler(ctx, w, r, gErr, http.StatusNotFound)
		}
		if !middleware.RequireIfMatch(w, r, cur.Version) {
			return rejected(errKindConflict, "If-Match precondition failed")
		}
		in.ExpectedVersion = cur.Version
		freeze, err := h.svc.ResetBreaker(ctx, in)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusNotFound)
		}
		middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, freeze, freeze.Version)
		return nil
	})
}
