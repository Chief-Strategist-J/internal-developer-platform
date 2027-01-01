package restv1

import (
	"context"
	"errors"
	"net/http"
	"slices"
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
	write := webhookSecretWrite(r, meta.TenantID)
	if !slices.Contains([]string{http.MethodGet, http.MethodPut, http.MethodDelete}, r.Method) {
		middleware.WriteMethodNotAllowed(w, r, http.MethodGet, http.MethodPut, http.MethodDelete)
		return
	}
	view, bad, err := h.applyWebhookSecret(ctx, r, write)
	if bad != 0 {
		h.writeError(ctx, w, r, newHandlerErr(bad, err.Error(), contracts.MsgWebhookSecretRequired, start, meta))
		return
	}
	if err != nil {
		fail(err)
		return
	}
	writeWebhookSecretView(w, r.WithContext(ctx), view)
}

func writeWebhookSecretView(w http.ResponseWriter, r *http.Request, view contracts.WebhookSecretView) {
	if view.Configured {
		w.Header().Set(constants.HeaderETag, contracts.WebhookSecretETag(view.Version))
	}
	w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, view)
}

func (h *GitOpsReconciliationHandler) applyWebhookSecret(ctx context.Context, r *http.Request, write contracts.WebhookSecretWrite) (contracts.WebhookSecretView, int, error) {
	switch r.Method {
	case http.MethodPut:
		var req contracts.SaveWebhookSecretRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			return contracts.WebhookSecretView{}, status, errors.New(code)
		}
		view, err := h.webhookSecrets.Save(ctx, write, req.Secret)
		return view, 0, err
	case http.MethodDelete:
		return contracts.WebhookSecretView{}, 0, h.webhookSecrets.Delete(ctx, write)
	}
	view, err := h.webhookSecrets.Get(ctx, write.TenantID)
	return view, 0, err
}

func webhookSecretWrite(r *http.Request, tenantID string) contracts.WebhookSecretWrite {
	return contracts.WebhookSecretWrite{
		TenantID: tenantID, ActorID: middleware.GetSubjectFromContext(r.Context()).ID,
		IfMatch: strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch)),
	}
}
