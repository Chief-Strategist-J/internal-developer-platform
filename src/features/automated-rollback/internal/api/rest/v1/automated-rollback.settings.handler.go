/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SETTINGS & OUTCOME HANDLERS (V.3 role 02, API v2.0, AP-02)

1. Purpose:
   - GET/PUT/PATCH /api/v1/automated-rollback/settings (effective values + source layer, ETag/If-Match)
     and POST rollbacks/{id}:mark-false-positive.
2. Invariants:
   - Tenant and actor come only from the verified principal; body and headers never choose them.
   - A missing If-Match is 428, a stale one 412; request-decode details are never echoed to the client.
   - Zero inline comments below this header.
*/

package restv1

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const invalidBodyDetail = "request body is not valid for this endpoint"

type settingsBody struct {
	Settings map[string]any `json:"settings"`
}

type falsePositiveBody struct {
	Reason string `json:"reason"`
}

func verifiedPrincipal(r *http.Request) (*authz.SubjectContext, error) {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil {
		return nil, sharederrors.NewUnauthorizedError("authenticated principal is required")
	}
	if sub.TenantID == "" || sub.ID == "" {
		return nil, sharederrors.NewForbiddenError("verified credential carries no tenant or subject")
	}
	return sub, nil
}

func parseIfMatch(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		return 0, sharederrors.NewPreconditionRequiredError("If-Match header is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(raw, "W/"), `"`), 10, 64)
	if err != nil || v < 0 {
		return 0, sharederrors.NewPreconditionFailedError("If-Match is not a valid settings ETag")
	}
	return v, nil
}

func writeSettings(w http.ResponseWriter, r *http.Request, out contracts.EffectiveSettings) {
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, out.Version))
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func (h *AutomatedRollbackHandler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "get_settings", func(ctx context.Context) error {
		sub, err := verifiedPrincipal(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnauthorized)
		}
		out, err := h.svc.GetEffectiveSettings(ctx, sub.TenantID)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusInternalServerError)
		}
		writeSettings(w, r, out)
		return nil
	})
}

func (h *AutomatedRollbackHandler) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "update_settings", func(ctx context.Context) error {
		sub, err := verifiedPrincipal(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnauthorized)
		}
		version, err := parseIfMatch(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusPreconditionRequired)
		}
		var body settingsBody
		if status, code, dErr := middleware.DecodeStrictJSON(r, &body); dErr != nil || body.Settings == nil {
			middleware.WriteProblem(w, r, boundedStatus(status), boundedCode(code), invalidBodyDetail)
			return instrument.Originate(errKindValidation, sharederrors.NewValidationError(invalidBodyDetail))
		}
		out, err := h.svc.UpdateSettings(ctx, contracts.UpdateSettingsInput{
			TenantID: sub.TenantID, ActorID: sub.ID, Settings: body.Settings, Replace: r.Method == http.MethodPut, IfVersion: version,
		})
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnprocessableEntity)
		}
		writeSettings(w, r, out)
		return nil
	})
}

func boundedStatus(status int) int {
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		return http.StatusBadRequest
	}
	return status
}

func boundedCode(code string) string {
	if code == "" {
		return constants.ErrCodeValidationFailed
	}
	return code
}

func (h *AutomatedRollbackHandler) HandleMarkFalsePositive(w http.ResponseWriter, r *http.Request) {
	_ = wrapHandler(r, "mark_false_positive", func(ctx context.Context) error {
		sub, err := verifiedPrincipal(r)
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusUnauthorized)
		}
		var body falsePositiveBody
		if status, code, dErr := middleware.DecodeStrictJSON(r, &body); dErr != nil {
			middleware.WriteProblem(w, r, boundedStatus(status), boundedCode(code), invalidBodyDetail)
			return instrument.Originate(errKindValidation, sharederrors.NewValidationError(invalidBodyDetail))
		}
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointAutomatedRollbackPrefix), ":mark-false-positive")
		ev, err := h.svc.MarkFalsePositive(ctx, contracts.MarkFalsePositiveInput{TenantID: sub.TenantID, PublicID: id, JudgedBy: sub.ID, Reason: strings.TrimSpace(body.Reason)})
		if err != nil {
			return failHandler(ctx, w, r, err, http.StatusConflict)
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, ev)
		return nil
	})
}
