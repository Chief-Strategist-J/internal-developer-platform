/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES POLICY SETTINGS HANDLER

  - The tenant comes from the verified principal; only a tenant admin may save.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func writePolicy(w http.ResponseWriter, r *http.Request, view contracts.PolicySettingsView) {
	w.Header().Set("Cache-Control", "no-store")
	if view.Version == 0 {
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, view, view.Version)
}

func (h *ServiceTemplatesHandler) GetPolicySettings(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.get_policy", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		tenantID, err := resolveTenant(r, "")
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		view, err := h.svc.PolicySettings(ctx, tenantID)
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		writePolicy(w, r, view)
		return nil
	})
}

func (h *ServiceTemplatesHandler) SavePolicySettings(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "service_templates.api.save_policy", func(ctx context.Context) error {
		r := r.WithContext(ctx)
		var dto contracts.PolicySettings
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return instrument.FromExternal(err)
		}
		tenantID, err := resolveTenant(r, "")
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		sub := middleware.GetSubjectFromContext(ctx)
		if sub == nil {
			return writeMappedErr(w, r, sharedErrors.NewForbiddenError(contracts.MsgPolicyAdmin))
		}
		view, err := h.svc.SavePolicySettings(ctx, service.SavePolicyInput{TenantID: tenantID, ActorID: sub.ID, IfMatch: r.Header.Get(constants.HeaderIfMatch), Settings: dto})
		if err != nil {
			return writeMappedErr(w, r, err)
		}
		writePolicy(w, r, view)
		return nil
	})
}
