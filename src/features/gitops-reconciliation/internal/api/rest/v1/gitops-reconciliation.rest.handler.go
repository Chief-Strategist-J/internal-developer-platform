package restv1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	gitopsService "internal-developer-platform/src/features/gitops-reconciliation/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
	"internal-developer-platform/src/shared/utils"
)

const (
	defaultWebhookReplayWindow = 5 * time.Minute
	defaultWebhookTenantID     = "platform"
)

type GitOpsReconciliationHandler struct {
	service    *gitopsService.GitOpsReconciliationService
	webhookCfg contracts.WebhookConfig
	apiCfg     config.APIConfig

	webhookSecrets *gitopsService.WebhookSecretService
}

func (h *GitOpsReconciliationHandler) SetWebhookSecrets(s *gitopsService.WebhookSecretService) {
	h.webhookSecrets = s
}

func NewGitOpsReconciliationHandler(s *gitopsService.GitOpsReconciliationService) *GitOpsReconciliationHandler {
	return NewGitOpsReconciliationHandlerWithSecret(s, "")
}

func NewGitOpsReconciliationHandlerWithSecret(s *gitopsService.GitOpsReconciliationService, webhookSecret string) *GitOpsReconciliationHandler {
	return NewGitOpsReconciliationHandlerWithConfig(s, contracts.WebhookConfig{
		Secret:               webhookSecret,
		ReplayWindow:         defaultWebhookReplayWindow,
		DefaultWebhookTenant: defaultWebhookTenantID,
	}, middleware.CurrentAPIConfig())
}

func NewGitOpsReconciliationHandlerWithConfig(
	s *gitopsService.GitOpsReconciliationService,
	webhookCfg contracts.WebhookConfig,
	apiCfg config.APIConfig,
) *GitOpsReconciliationHandler {
	if webhookCfg.ReplayWindow <= 0 {
		webhookCfg.ReplayWindow = defaultWebhookReplayWindow
	}
	if webhookCfg.DefaultWebhookTenant == "" {
		webhookCfg.DefaultWebhookTenant = defaultWebhookTenantID
	}
	if apiCfg.Limits.MaxBodyBytes <= 0 {
		apiCfg = middleware.CurrentAPIConfig()
	}
	return &GitOpsReconciliationHandler{service: s, webhookCfg: webhookCfg, apiCfg: apiCfg}
}

func resolveErrorStatus(err error) (int, string) {
	var appErr *sharedErrors.ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode, appErr.CanonicalCode
	}
	msg := err.Error()
	if strings.Contains(msg, "validation") {
		return http.StatusBadRequest, "VALIDATION_FAILED"
	}
	if strings.Contains(msg, "signature") || strings.Contains(msg, "unauthorized") {
		return http.StatusUnauthorized, "UNAUTHENTICATED"
	}
	if strings.Contains(msg, "prohibited") || strings.Contains(msg, "forbidden") {
		return http.StatusForbidden, "FORBIDDEN"
	}
	if strings.Contains(msg, "not found") {
		return http.StatusNotFound, "NOT_FOUND"
	}
	if strings.Contains(msg, "conflict") || strings.Contains(msg, "transition") {
		return http.StatusConflict, "STATE_CONFLICT"
	}
	return http.StatusInternalServerError, "INTERNAL_ERROR"
}

func (h *GitOpsReconciliationHandler) startHandlerSpan(w http.ResponseWriter, r *http.Request, spanName string, meta utils.IngressMetadata) (context.Context, func()) {
	ctx := observability.WithErrorLedger(observability.WithTenantID(r.Context(), meta.TenantID))
	ctx, span := observability.GetTracer().StartSpan(ctx, spanName,
		attribute.String("tenant.id", meta.TenantID),
		attribute.String("correlation.id", meta.CorrelationID),
		attribute.String("http.method", r.Method),
		attribute.String(instrument.AttrHTTPRoute, r.Pattern),
	)
	sc := span.SpanContext()
	if sc.IsValid() {
		w.Header().Set("X-Trace-Id", sc.TraceID().String())
		w.Header().Set("X-Span-Id", sc.SpanID().String())
		if meta.Traceparent == "" {
			w.Header().Set(constants.HeaderTraceparent, fmt.Sprintf("00-%s-%s-01", sc.TraceID().String(), sc.SpanID().String()))
		}
	}
	return ctx, func() { span.End() }
}

type handlerError struct {
	status int
	code   string
	msg    string
	start  time.Time
	meta   utils.IngressMetadata
	cause  error
}

func (he handlerError) because(err error) handlerError {
	he.cause = err
	return he
}

func newHandlerErr(status int, code, msg string, start time.Time, meta utils.IngressMetadata) handlerError {
	return handlerError{status: status, code: code, msg: msg, start: start, meta: meta}
}

func (h *GitOpsReconciliationHandler) ConfigureSecretMechanism(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.configure_secret", meta)
	defer endSpan()

	var cfg contracts.SecretBackendConfig
	if status, code, err := middleware.DecodeStrictJSON(r, &cfg); err != nil {
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	if cfg.TenantID == "" {
		cfg.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cfg.TenantID); err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	saved, err := h.service.ConfigureSecretMechanism(ctx, cfg)
	if err != nil {
		h.writeError(ctx, w, r, newHandlerErr(http.StatusBadRequest, "VALIDATION_FAILED", err.Error(), start, meta).because(err))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, saved)
}

func (h *GitOpsReconciliationHandler) GetSecretMechanismConfig(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.get_secret_config", meta)
	defer endSpan()

	cfg, err := h.service.GetSecretMechanismConfig(ctx, meta.TenantID)
	if err != nil {
		h.writeError(ctx, w, r, newHandlerErr(http.StatusNotFound, "NOT_FOUND", err.Error(), start, meta).because(err))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, cfg)
}

func (h *GitOpsReconciliationHandler) ValidateSecretManifest(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.validate_secret_manifest", meta)
	defer endSpan()

	var reqBody struct {
		Mechanism           contracts.SecretMechanismType `json:"mechanism"`
		HasPlaintextData    bool                          `json:"hasPlaintextData"`
		PluginInjectsValues bool                          `json:"pluginInjectsValues"`
	}
	if status, code, err := middleware.DecodeStrictJSON(r, &reqBody); err != nil {
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	result := h.service.ValidateSecretManifest(ctx, reqBody.Mechanism, reqBody.HasPlaintextData, reqBody.PluginInjectsValues)
	if !result.Allowed {
		h.writeError(ctx, w, r, newHandlerErr(http.StatusForbidden, constants.ErrCodeForbidden, result.Reason, start, meta))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, result)
}

func (h *GitOpsReconciliationHandler) rollout(ctx context.Context, cmd contracts.FleetRolloutCommand) (*contracts.FleetRolloutResult, error) {
	if len(cmd.Targets) > middleware.CurrentAPIConfig().Batch.MaxItems {
		return nil, sharedErrors.NewValidationError(fmt.Sprintf("targets allows at most %d entries", middleware.CurrentAPIConfig().Batch.MaxItems)).At("targets")
	}
	result, err := h.service.ExecuteFleetRingRollout(ctx, cmd)
	if result != nil && result.Halted {
		return result, nil
	}
	return result, err
}

func (h *GitOpsReconciliationHandler) ExecuteFleetRollout(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.fleet_rollout", meta)
	defer endSpan()

	var cmd contracts.FleetRolloutCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	result, err := h.rollout(ctx, cmd)
	if err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, result)
}

func (h *GitOpsReconciliationHandler) TriggerSync(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.trigger_sync", meta)
	defer endSpan()

	cmd, herr := decodeAndBindSyncCmd(r, start, meta)
	if herr != nil {
		h.writeError(ctx, w, r, *herr)
		return
	}
	result, err := h.service.TriggerReconciliation(ctx, cmd)
	if err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusAccepted, result)
}

func decodeAndBindSyncCmd(r *http.Request, start time.Time, meta utils.IngressMetadata) (contracts.SyncCommand, *handlerError) {
	var cmd contracts.SyncCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		herr := newHandlerErr(status, code, err.Error(), start, meta).because(err)
		return cmd, &herr
	}
	if cmd.ID == "" {
		cmd.ID = fmt.Sprintf("rec-%s", ids.Hex(13))
	}
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		status, code := resolveErrorStatus(err)
		herr := newHandlerErr(status, code, err.Error(), start, meta).because(err)
		return cmd, &herr
	}
	if cmd.IdempotencyKey == "" {
		cmd.IdempotencyKey = meta.IdempotencyKey
	}
	return cmd, nil
}

func (h *GitOpsReconciliationHandler) ListReconciliations(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.list_reconciliations", meta)
	defer endSpan()

	q := r.URL.Query()
	filterHash := middleware.BuildFilterHash("serviceId="+q.Get("serviceId"), "syncPhase="+q.Get("syncPhase"))
	pageRequest, pErr := middleware.ParsePageRequest(r, filterHash)
	if pErr != nil {
		status, code := resolveErrorStatus(pErr)
		h.writeError(ctx, w, r, newHandlerErr(status, code, pErr.Error(), start, meta).because(pErr))
		return
	}
	records, err := h.service.ListReconciliations(ctx, contracts.FilterCriteria{
		TenantID: meta.TenantID, ServiceID: q.Get("serviceId"), SyncPhase: contracts.SyncPhase(q.Get("syncPhase")), LastID: pageRequest.LastID, Limit: pageRequest.Limit,
	})
	if err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageRequest, records, func(rec contracts.ReconciliationRecord) string { return rec.ID })
	middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
}

func (h *GitOpsReconciliationHandler) GetReconciliation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.get_reconciliation", meta)
	defer endSpan()

	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointReconciliationsPrefix), "/diff")
	record, err := h.service.GetReconciliation(ctx, meta.TenantID, id)
	if err != nil || record == nil {
		h.writeError(ctx, w, r, newHandlerErr(http.StatusNotFound, "NOT_FOUND", "reconciliation not found", start, meta).because(err))
		return
	}
	if err := middleware.VerifyPrincipalMatch(r, record.TenantID); err != nil {
		status, code := resolveErrorStatus(err)
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, record)
}

func (h *GitOpsReconciliationHandler) GetDriftDiff(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.get_drift_diff", meta)
	defer endSpan()

	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, constants.EndpointReconciliationsPrefix), "/diff")
	diffReport, err := h.service.InspectDrift(ctx, meta.TenantID, id)
	if err != nil {
		status, code := http.StatusInternalServerError, "INTERNAL_ERROR"
		if strings.Contains(err.Error(), "not found") {
			status, code = http.StatusNotFound, "NOT_FOUND"
		}
		h.writeError(ctx, w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
		return
	}
	items, paged, err := middleware.PaginateSlice(r.WithContext(ctx), diffReport.Items, driftItemID, id)
	if err != nil {
		middleware.WriteError(w, r.WithContext(ctx), err)
		return
	}
	page := *diffReport
	page.Items = items
	middleware.WriteSuccessEnvelope(w, paged, http.StatusOK, page)
}

func driftItemID(item contracts.ClassifiedDriftItem) string {
	return strings.Join([]string{item.ResourceKind, item.Namespace, item.ResourceName, item.FieldPath}, "/")
}

func (h *GitOpsReconciliationHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	meta := middleware.ExtractIngressMetadata(r)
	ctx, endSpan := h.startHandlerSpan(w, r, "gitops_reconciliation.handle_webhook", meta)
	defer endSpan()
	if resilience.IsIntegrationDisabled("gitops-reconciliation-argocd-webhook", "enable_gitops_argocd_webhook") {
		h.writeWebhookErr(w, r.WithContext(ctx), sharedErrors.NewDownstreamUnavailableError("gitops webhook integration disabled by kill switch"), start, meta)
		return
	}
	bodyBytes, tenantID, err := h.verifyWebhookRawRequest(w, r)
	if err != nil {
		h.writeWebhookErr(w, r.WithContext(ctx), err, start, meta)
		return
	}
	payload, herr := decodeWebhookPayloadBytes(bodyBytes, start, meta)
	if herr != nil {
		h.writeError(ctx, w, r, *herr)
		return
	}
	in := h.webhookIngressInput(tenantID, bodyBytes, payload)
	result, err := h.service.IngestWebhook(ctx, in)
	if err != nil {
		h.writeWebhookErr(w, r.WithContext(ctx), err, start, meta)
		return
	}
	middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusAccepted, result)
}

// The HMAC covers only the body, so no header may pick the tenant or the dedupe key.
func (h *GitOpsReconciliationHandler) webhookIngressInput(tenantID string, body []byte, payload contracts.GitOpsWebhookPayload) contracts.WebhookIngressInput {
	return contracts.WebhookIngressInput{
		TenantID: tenantID, DeliveryKey: webhookReplayKey(body),
		Payload: payload, Body: body, Retention: h.webhookCfg.InboxRetention,
	}
}

func (h *GitOpsReconciliationHandler) verifyWebhookRawRequest(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	bodyBytes, err := readWebhookRawBody(w, r, h.apiCfg.Limits.MaxBodyBytes)
	if err != nil {
		return nil, "", err
	}
	if err := validateWebhookTimestamp(r, time.Now().UTC(), h.webhookCfg.ReplayWindow); err != nil {
		return nil, "", err
	}
	if rules.VerifyWebhookHMAC(bodyBytes, webhookSignature(r), h.webhookCfg.Secret) {
		return bodyBytes, h.webhookCfg.DefaultWebhookTenant, nil
	}
	if h.webhookSecrets != nil {
		tenantID, err := h.webhookSecrets.MatchTenant(r.Context(), bodyBytes, webhookSignature(r))
		if err != nil {
			return nil, "", err
		}
		if tenantID != "" {
			return bodyBytes, tenantID, nil
		}
	}
	return nil, "", sharedErrors.NewUnauthorizedError("invalid webhook HMAC signature")
}

func readWebhookRawBody(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, error) {
	reader := r.Body
	if maxBytes > 0 {
		reader = http.MaxBytesReader(w, r.Body, maxBytes)
	}
	bodyBytes, err := io.ReadAll(reader)
	var maxErr *http.MaxBytesError
	if stdErrors.As(err, &maxErr) {
		return nil, &sharedErrors.ApplicationError{StatusCode: http.StatusRequestEntityTooLarge, CanonicalCode: constants.ErrCodePayloadTooLarge, Message: "webhook payload exceeds maximum size"}
	}
	if err != nil {
		return nil, sharedErrors.NewValidationError("failed to read webhook payload")
	}
	return bodyBytes, nil
}

func (h *GitOpsReconciliationHandler) writeWebhookErr(w http.ResponseWriter, r *http.Request, err error, start time.Time, meta utils.IngressMetadata) {
	status, code := resolveErrorStatus(err)
	h.writeError(r.Context(), w, r, newHandlerErr(status, code, err.Error(), start, meta).because(err))
}

func webhookSignature(r *http.Request) string {
	if sig := r.Header.Get("X-Hub-Signature-256"); sig != "" {
		return sig
	}
	return r.Header.Get("X-ArgoCD-Signature")
}

func validateWebhookTimestamp(r *http.Request, now time.Time, window time.Duration) error {
	rawTS := strings.TrimSpace(r.Header.Get("X-GitOps-Timestamp"))
	if rawTS == "" {
		rawTS = strings.TrimSpace(r.Header.Get("X-Hub-Timestamp"))
	}
	if rawTS == "" {
		return sharedErrors.NewUnauthorizedError("webhook timestamp header is required")
	}
	ts, err := parseWebhookTime(rawTS)
	if err != nil {
		return sharedErrors.NewUnauthorizedError("invalid webhook timestamp")
	}
	if now.Sub(ts) > window || ts.Sub(now) > window {
		return sharedErrors.NewUnauthorizedError("stale webhook timestamp rejected")
	}
	return nil
}

func parseWebhookTime(raw string) (time.Time, error) {
	if unixSec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(unixSec, 0).UTC(), nil
	}
	return time.Parse(time.RFC3339, raw)
}

func webhookReplayKey(body []byte) string {
	sum := sha256.Sum256(body)
	return "body:" + hex.EncodeToString(sum[:])
}

func decodeWebhookPayloadBytes(bodyBytes []byte, start time.Time, meta utils.IngressMetadata) (contracts.GitOpsWebhookPayload, *handlerError) {
	var payload contracts.GitOpsWebhookPayload
	dec := json.NewDecoder(bytes.NewReader(bodyBytes))
	if err := dec.Decode(&payload); err != nil {
		herr := newHandlerErr(http.StatusBadRequest, "VALIDATION_FAILED", "invalid json payload", start, meta).because(instrument.FromExternal(err))
		return payload, &herr
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		herr := newHandlerErr(http.StatusBadRequest, "VALIDATION_FAILED", "unexpected trailing JSON payload", start, meta)
		return payload, &herr
	}
	return payload, nil
}

func (h *GitOpsReconciliationHandler) writeError(ctx context.Context, w http.ResponseWriter, r *http.Request, he handlerError) {
	span := observability.CurrentSpan(ctx)
	cause := he.cause
	if cause == nil {
		cause = instrument.NewError(he.code, he.msg)
	}
	observability.RecordError(span, cause)
	span.SetAttributes(attribute.String("error.type", he.code), attribute.Int("http.status_code", he.status))

	logger := observability.GetLogger()
	logFields := []observability.Field{
		observability.String("error.type", he.code),
		observability.String("error", he.msg),
		observability.Int("http.status_code", he.status),
		observability.String("request_id", he.meta.RequestID),
		observability.String("correlation_id", he.meta.CorrelationID),
		observability.Int64("duration_ms", time.Since(he.start).Milliseconds()),
	}
	if he.status >= http.StatusInternalServerError {
		logger.Error(ctx, "gitops reconciliation handler error", logFields...)
	} else {
		logger.Warn(ctx, "gitops reconciliation client rejection", logFields...)
	}
	middleware.WriteProblem(w, r.WithContext(ctx), he.status, he.code, he.msg)
}
