/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK REASONS HANDLERS (V.3 role 02, API v2.0)

 1. Purpose: GET and POST /api/v1/automated-rollback/rollbacks/reasons.
 2. Invariants: tenant and actor come only from the verified principal; the body is a closed {code,label,category};
    POST returns 201 when created and 200 when the identical reason already exists; zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (h *AutomatedRollbackHandler) HandleListReasons(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "list_reasons", func(ctx context.Context) error {
		sub, err := verifiedPrincipal(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnauthorized)
		}
		out, err := h.svc.ListReasons(ctx, sub.TenantID)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusInternalServerError)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleCreateReason(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "create_reason", func(ctx context.Context) error {
		sub, err := verifiedPrincipal(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnauthorized)
		}
		var body contracts.RollbackReason
		if status, code, dErr := middleware.DecodeStrictJSON(r, &body); dErr != nil {
			middleware.WriteProblem(w, r, boundedStatus(status), boundedCode(code), invalidBodyDetail)
			return instrument.Originate(errKindValidation, sharederrors.NewValidationError(invalidBodyDetail))
		}
		out, created, err := h.svc.CreateReason(ctx, sub.TenantID, sub.ID, body)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		middleware.WriteSuccessEnvelope(w, r, status, out)
		return nil
	})
}
