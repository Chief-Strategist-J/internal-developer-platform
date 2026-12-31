package restv1

import (
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

// HandleWebhookSecret reads, saves and removes the caller's tenant webhook secret; the value is never returned.
func (h *GitOpsReconciliationHandler) HandleWebhookSecret(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.webhook_secret", meta)
	defer endSpan()
	fail := func(err error) {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
	}
	if err := middleware.VerifyPrincipalMatch(r, meta.TenantID); err != nil {
		fail(err)
		return
	}
	write := contracts.WebhookSecretWrite{
		TenantID: meta.TenantID, ActorID: middleware.GetSubjectFromContext(r.Context()).ID,
		IfMatch: strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch)),
	}
	var view contracts.WebhookSecretView
	var err error
	switch r.Method {
	case http.MethodGet:
		view, err = h.webhookSecrets.Get(ctx, meta.TenantID)
	case http.MethodPut:
		var req contracts.SaveWebhookSecretRequest
		if status, code, derr := middleware.DecodeStrictJSON(r, &req); derr != nil {
			h.writeError(ctx, w, r, newHandlerErr(status, code, contracts.MsgWebhookSecretRequired, start, meta))
			return
		}
		view, err = h.webhookSecrets.Save(ctx, write, req.Secret)
	case http.MethodDelete:
		err = h.webhookSecrets.Delete(ctx, write)
	default:
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPut, http.MethodDelete)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	if view.Configured {
		w.Header().Set(constants.HeaderETag, contracts.WebhookSecretETag(view.Version))
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, view)
}
