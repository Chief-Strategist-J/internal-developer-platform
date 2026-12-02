/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION REST HANDLER (V.3 role 02, OB v4.0, 2-apis)

 1. Role:
    - Exposes HTTP handlers for OIDC PKCE flow, session refresh/logout, backchannel/SSF signals,
      SCIM 2.0 Users & Groups, directory reconciliation, security-approved group mappings,
      CI OIDC trust, WIF token exchange, phishing-resistant MFA step-up, and break-glass access.
 2. Invariants:
    - Every response uses shared types.ApiResponse envelope with Meta built by utils.BuildResponseMeta.
    - Closed JSON decoding via dec.DisallowUnknownFields() and trailing-token rejection.
    - Optimistic locking enforces If-Match / ETag with HTTP 412 Precondition Failed on mismatch.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
	"internal-developer-platform/src/shared/utils"
)

type IdentityHandler struct {
	svc *service.IdentityService
}

func NewIdentityHandler(svc *service.IdentityService) *IdentityHandler {
	return &IdentityHandler{svc: svc}
}

func newCorrelationFallback(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func extractIngressMeta(r *http.Request) utils.IngressMetadata {
	reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
	if reqID == "" {
		reqID = newCorrelationFallback("req")
	}
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-Id"))
	if corrID == "" {
		corrID = reqID
	}
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-Id"))
	if tenantID == "" {
		tenantID = strings.TrimSpace(r.URL.Query().Get("tenantId"))
	}
	if tenantID == "" {
		tenantID = "default"
	}
	return utils.IngressMetadata{
		Traceparent:    strings.TrimSpace(r.Header.Get("traceparent")),
		RequestID:      reqID,
		CorrelationID:  corrID,
		CausationID:    strings.TrimSpace(r.Header.Get("X-Causation-Id")),
		TenantID:       tenantID,
		ClientID:       strings.TrimSpace(r.Header.Get("X-Client-Id")),
		UserID:         strings.TrimSpace(r.Header.Get("X-User-Id")),
		IdempotencyKey: strings.TrimSpace(r.Header.Get("Idempotency-Key")),
		APIVersion:     "v1",
		IfMatch:        strings.TrimSpace(r.Header.Get("If-Match")),
		StartTime:      time.Now().UTC(),
	}
}

func setResponseHeaders(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, etagVersion int64) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-Id", meta.RequestID)
	w.Header().Set("X-Correlation-Id", meta.CorrelationID)
	w.Header().Set("X-Trace-Id", instrument.TraceID(r.Context()))
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	if etagVersion > 0 {
		w.Header().Set("ETag", `"`+strconv.FormatInt(etagVersion, 10)+`"`)
	}
}

func writeEnvelopeSuccess(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, status int, data any, etagVersion int64) {
	setResponseHeaders(w, r, meta, etagVersion)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{
		Success:    true,
		StatusCode: status,
		Data:       data,
		Error:      nil,
		Meta:       utils.BuildResponseMeta(meta),
	})
}

func writeEnvelopeError(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, statusOverride int, err error) {
	status := http.StatusBadRequest
	code := "BAD_REQUEST"
	retryable := false
	msg := err.Error()

	if appErr, ok := err.(*errors.ApplicationError); ok {
		status = appErr.StatusCode
		code = appErr.CanonicalCode
		msg = appErr.Message
		retryable = appErr.Retryable
	} else {
		switch {
		case errors.IsNotFoundError(err):
			status = http.StatusNotFound
			code = "NOT_FOUND"
		case errors.IsConflictError(err):
			status = http.StatusConflict
			code = "CONFLICT"
		case errors.IsUnauthorizedError(err):
			status = http.StatusUnauthorized
			code = "UNAUTHORIZED"
		case errors.IsForbiddenError(err):
			status = http.StatusForbidden
			code = "FORBIDDEN"
		}
	}
	if statusOverride > 0 {
		status = statusOverride
		if statusOverride == http.StatusPreconditionFailed {
			code = "PRECONDITION_FAILED"
		}
	}

	logger := observability.GetLogger()
	if status >= 500 {
		logger.Error(r.Context(), "identity-integration handler server error",
			observability.String("error", msg),
			observability.Int("http.status_code", status),
			observability.String("http.method", r.Method),
			observability.String("http.path", r.URL.Path),
		)
	} else {
		logger.Warn(r.Context(), "identity-integration handler client error",
			observability.String("error", msg),
			observability.Int("http.status_code", status),
			observability.String("http.method", r.Method),
			observability.String("http.path", r.URL.Path),
		)
	}

	setResponseHeaders(w, r, meta, 0)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{
		Success:    false,
		StatusCode: status,
		Data:       nil,
		Error: &types.ResponseError{
			Code:      code,
			Message:   msg,
			Retryable: retryable,
		},
		Meta: utils.BuildResponseMeta(meta),
	})
}

func decodeClosedJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.NewValidationError("invalid or disallowed fields in JSON body: " + err.Error())
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.NewValidationError("trailing data after JSON object")
	}
	return nil
}

func parseIfMatchVersion(ifMatch string) (int64, bool) {
	cleaned := strings.TrimSpace(strings.Trim(ifMatch, `"`))
	cleaned = strings.TrimPrefix(cleaned, "W/")
	cleaned = strings.Trim(cleaned, `"`)
	if cleaned == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func effectiveTenant(meta utils.IngressMetadata, explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	return meta.TenantID
}

func effectiveActor(meta utils.IngressMetadata, explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	if meta.UserID != "" {
		return meta.UserID
	}
	return "security-admin"
}

func extractPathSegment(path string, prefix string) string {
	trimmed := strings.TrimPrefix(path, prefix)
	trimmed = strings.Trim(trimmed, "/")
	if idx := strings.Index(trimmed, "/"); idx >= 0 {
		return trimmed[:idx]
	}
	return trimmed
}

type oidcCallbackRequest struct {
	TenantID      string                     `json:"tenantId"`
	IssuerURL     string                     `json:"issuerUrl"`
	Code          string                     `json:"code"`
	RedirectURI   string                     `json:"redirectUri"`
	PKCEVerifier  string                     `json:"pkceVerifier"`
	State         string                     `json:"state,omitempty"`
	ExpectedNonce string                     `json:"expectedNonce"`
	RawIDToken    string                     `json:"rawIdToken,omitempty"`
	Claims        *contracts.OIDCTokenClaims `json:"claims,omitempty"`
}

type sessionRefRequest struct {
	TenantID  string `json:"tenantId"`
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason"`
}

type reconcileTriggerRequest struct {
	TenantID string                          `json:"tenantId"`
	Roster   *contracts.ReconciliationRoster `json:"roster,omitempty"`
}

type approveByIDRequest struct {
	TenantID        string `json:"tenantId"`
	ID              string `json:"id"`
	UserID          string `json:"userId"`
	Approver        string `json:"approver"`
	ExpectedVersion int64  `json:"expectedVersion"`
}

type userPatchRequest struct {
	Status          string `json:"status"`
	Reason          string `json:"reason"`
	ExpectedVersion int64  `json:"expectedVersion"`
}

type scimGroupRequest struct {
	TenantID    string `json:"tenantId"`
	GroupID     string `json:"groupId"`
	DisplayName string `json:"displayName"`
}

type mfaStepUpRequest struct {
	TenantID  string   `json:"tenantId"`
	SessionID string   `json:"sessionId"`
	AMR       []string `json:"amr"`
}

type breakglassRequest struct {
	TenantID  string `json:"tenantId"`
	HolderOne string `json:"holderOne"`
	HolderTwo string `json:"holderTwo"`
	Reason    string `json:"reason"`
}

func (h *IdentityHandler) HandleOIDCAuthorize(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.oidc.authorize.handler", func(ctx context.Context) error {
		issuerURL := strings.TrimSpace(r.URL.Query().Get("issuer_url"))
		if issuerURL == "" {
			issuerURL = strings.TrimSpace(r.URL.Query().Get("issuerUrl"))
		}
		redirectURI := strings.TrimSpace(r.URL.Query().Get("redirect_uri"))
		verifier := strings.TrimSpace(r.URL.Query().Get("code_verifier"))
		res, err := h.svc.BuildOIDCAuthorizePayload(ctx, meta.TenantID, issuerURL, redirectURI, verifier)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "idp_oidc_state",
			Value:    res["state"],
			Path:     "/",
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   600,
		})
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, res, 0)
		return nil
	}, attribute.String("tenant.id", meta.TenantID))
}

func (h *IdentityHandler) HandleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.oidc.callback.handler", func(ctx context.Context) error {
		var req oidcCallbackRequest
		if r.Method == http.MethodGet {
			q := r.URL.Query()
			req.TenantID = strings.TrimSpace(q.Get("tenantId"))
			req.IssuerURL = strings.TrimSpace(q.Get("issuer_url"))
			if req.IssuerURL == "" {
				req.IssuerURL = strings.TrimSpace(q.Get("issuerUrl"))
			}
			req.Code = strings.TrimSpace(q.Get("code"))
			req.RedirectURI = strings.TrimSpace(q.Get("redirect_uri"))
			if req.RedirectURI == "" {
				req.RedirectURI = strings.TrimSpace(q.Get("redirectUri"))
			}
			req.PKCEVerifier = strings.TrimSpace(q.Get("code_verifier"))
			if req.PKCEVerifier == "" {
				req.PKCEVerifier = strings.TrimSpace(q.Get("pkceVerifier"))
			}
			req.State = strings.TrimSpace(q.Get("state"))
			req.ExpectedNonce = strings.TrimSpace(q.Get("nonce"))
			req.RawIDToken = strings.TrimSpace(q.Get("id_token"))
		} else {
			if err := decodeClosedJSON(r, &req); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
				return nil
			}
		}
		if c, cErr := r.Cookie("idp_oidc_state"); cErr == nil && strings.TrimSpace(c.Value) != "" {
			if req.State == "" || c.Value != req.State {
				writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, errors.NewValidationError("CSRF violation: OIDC pre-session cookie state mismatch"))
				return nil
			}
		}
		tenant := effectiveTenant(meta, req.TenantID)
		sess, usr, err := h.svc.CompleteOIDCCallbackWithToken(ctx, tenant, req.IssuerURL, req.Code, req.RedirectURI, req.PKCEVerifier, req.State, req.ExpectedNonce, req.RawIDToken, req.Claims)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "idp_session_id",
			Value:    sess.ID,
			Path:     "/",
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   28800,
		})
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{
			"session": sess,
			"user":    usr,
		}, usr.Version)
		return nil
	}, attribute.String("tenant.id", meta.TenantID))
}

func (h *IdentityHandler) HandleSessionsRefresh(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.refresh.handler", func(ctx context.Context) error {
		var req sessionRefRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		sess, err := h.svc.RefreshSession(ctx, effectiveTenant(meta, req.TenantID), req.SessionID)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, sess, sess.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSessionsLogout(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.logout.handler", func(ctx context.Context) error {
		var req sessionRefRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		reason := req.Reason
		if reason == "" {
			reason = "user_logout"
		}
		if err := h.svc.RevokeSession(ctx, effectiveTenant(meta, req.TenantID), req.SessionID, reason); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"revoked": true, "sessionId": req.SessionID}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleOIDCBackchannelLogout(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.oidc.backchannel_logout.handler", func(ctx context.Context) error {
		var sig contracts.SignalEvent
		if err := decodeClosedJSON(r, &sig); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		if sig.Source == "" {
			sig.Source = "oidc-backchannel-logout"
		}
		if err := h.svc.IngestSecuritySignal(ctx, meta.TenantID, sig); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"accepted": true}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSSFEvents(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ssf.events.handler", func(ctx context.Context) error {
		var sig contracts.SignalEvent
		if err := decodeClosedJSON(r, &sig); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		if sig.Source == "" {
			sig.Source = "ssf-receiver"
		}
		if err := h.svc.IngestSecuritySignal(ctx, meta.TenantID, sig); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusAccepted, map[string]any{"processed": true}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMUsers(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.users.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			users, err := h.svc.ListActiveUsers(ctx, meta.TenantID)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, users, 0)
			return nil
		}
		var u contracts.IdentityUser
		if err := decodeClosedJSON(r, &u); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		u.TenantID = effectiveTenant(meta, u.TenantID)
		saved, err := h.svc.SCIMSyncUser(ctx, u)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMUserByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.user_item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/scim/v2/Users/")
		if r.Method == http.MethodGet {
			usr, err := h.svc.GetUserByID(ctx, meta.TenantID, id)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			if usr == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("user not found"))
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, usr, usr.Version)
			return nil
		}
		if r.Method == http.MethodDelete {
			var expected int64
			if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
				expected = v
			}
			if err := h.svc.SuspendUser(ctx, meta.TenantID, id, effectiveActor(meta, ""), "scim_delete", expected); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"suspended": true, "id": id}, 0)
			return nil
		}
		var u contracts.IdentityUser
		if err := decodeClosedJSON(r, &u); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		u.TenantID = effectiveTenant(meta, u.TenantID)
		u.ID = id
		saved, err := h.svc.SCIMSyncUser(ctx, u)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMGroups(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.groups.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			maps, err := h.svc.ListGroupMappings(ctx, meta.TenantID)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, maps, 0)
			return nil
		}
		var req scimGroupRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		res, err := h.svc.SyncSCIMGroup(ctx, effectiveTenant(meta, req.TenantID), req.GroupID, req.DisplayName)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, res, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMGroupByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.group_item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/scim/v2/Groups/")
		res, err := h.svc.SyncSCIMGroup(ctx, meta.TenantID, id, id)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, res, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleReconcileTrigger(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.reconcile.trigger.handler", func(ctx context.Context) error {
		var req reconcileTriggerRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		suspended, err := h.svc.TriggerReconciliation(ctx, effectiveTenant(meta, req.TenantID), req.Roster)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"suspendedCount": suspended}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleGroupMappings(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.group_mappings.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			items, err := h.svc.ListGroupMappings(ctx, meta.TenantID)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, items, 0)
			return nil
		}
		var mp contracts.GroupRoleMapping
		if err := decodeClosedJSON(r, &mp); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		mp.TenantID = effectiveTenant(meta, mp.TenantID)
		created, err := h.svc.CreateGroupMapping(ctx, mp)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, created, created.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleGroupMappingByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.group_mapping_item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/group-mappings/")
		var expected int64
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			expected = v
		}
		if r.Method == http.MethodDelete {
			if err := h.svc.RevokeGroupMapping(ctx, meta.TenantID, id, effectiveActor(meta, ""), expected); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"revoked": true, "id": id}, 0)
			return nil
		}
		writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusMethodNotAllowed, errors.NewValidationError("method not allowed"))
		return nil
	})
}

func (h *IdentityHandler) HandleGroupMappingsApprove(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.group_mappings.approve.handler", func(ctx context.Context) error {
		var req approveByIDRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		ver := req.ExpectedVersion
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			ver = v
		}
		res, err := h.svc.ApproveGroupMapping(ctx, effectiveTenant(meta, req.TenantID), req.ID, effectiveActor(meta, req.Approver), ver)
		if err != nil {
			statusOverride := 0
			if meta.IfMatch != "" && errors.IsConflictError(err) {
				statusOverride = http.StatusPreconditionFailed
			}
			writeEnvelopeError(w, r.WithContext(ctx), meta, statusOverride, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, res, res.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleProviders(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.providers.list.handler", func(ctx context.Context) error {
		items, err := h.svc.ListIssuers(ctx, meta.TenantID)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, items, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleIssuers(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.issuers.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			items, err := h.svc.ListIssuers(ctx, meta.TenantID)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, items, 0)
			return nil
		}
		var iss contracts.IdentityIssuer
		if err := decodeClosedJSON(r, &iss); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		iss.TenantID = effectiveTenant(meta, iss.TenantID)
		saved, err := h.svc.RegisterIssuer(ctx, iss)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleUserByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.users.item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/users/")
		if r.Method == http.MethodGet {
			usr, err := h.svc.GetUserByID(ctx, meta.TenantID, id)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			if usr == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("user not found"))
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, usr, usr.Version)
			return nil
		}
		if r.Method == http.MethodDelete {
			ver, ok := parseIfMatchVersion(meta.IfMatch)
			if !ok {
				ver = 0
			}
			if err := h.svc.SuspendUser(ctx, meta.TenantID, id, effectiveActor(meta, ""), "user_deleted", ver); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"suspended": true, "id": id}, 0)
			return nil
		}
		if r.Method == http.MethodPatch {
			ifVer, hasIfMatch := parseIfMatchVersion(meta.IfMatch)
			if !hasIfMatch {
				writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusPreconditionFailed, errors.NewConflictError("If-Match header with numeric ETag version required for PATCH"))
				return nil
			}
			var req userPatchRequest
			if err := decodeClosedJSON(r, &req); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
				return nil
			}
			usr, err := h.svc.GetUserByID(ctx, meta.TenantID, id)
			if err != nil || usr == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("user not found"))
				return nil
			}
			if usr.Version != ifVer {
				writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusPreconditionFailed, errors.NewConflictError("ETag mismatch"))
				return nil
			}
			if strings.EqualFold(req.Status, string(contracts.UserStatusActive)) {
				updated, err := h.svc.ApproveUser(ctx, meta.TenantID, id, effectiveActor(meta, ""), ifVer)
				if err != nil {
					writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
					return nil
				}
				writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, updated, updated.Version)
				return nil
			}
			if err := h.svc.SuspendUser(ctx, meta.TenantID, id, effectiveActor(meta, ""), req.Reason, ifVer); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"id": id, "status": "SUSPENDED"}, ifVer+1)
			return nil
		}
		writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusMethodNotAllowed, errors.NewValidationError("method not allowed"))
		return nil
	})
}

func (h *IdentityHandler) HandleUsersApprove(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.users.approve.handler", func(ctx context.Context) error {
		var req approveByIDRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		userID := req.UserID
		if userID == "" {
			userID = req.ID
		}
		ver := req.ExpectedVersion
		if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
			ver = v
		}
		updated, err := h.svc.ApproveUser(ctx, effectiveTenant(meta, req.TenantID), userID, effectiveActor(meta, req.Approver), ver)
		if err != nil {
			statusOverride := 0
			if meta.IfMatch != "" && errors.IsConflictError(err) {
				statusOverride = http.StatusPreconditionFailed
			}
			writeEnvelopeError(w, r.WithContext(ctx), meta, statusOverride, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, updated, updated.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSessions(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.list.handler", func(ctx context.Context) error {
		userID := strings.TrimSpace(r.URL.Query().Get("userId"))
		items, err := h.svc.ListUserSessions(ctx, meta.TenantID, userID)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, items, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSessionByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.item.handler", func(ctx context.Context) error {
		sid := extractPathSegment(r.URL.Path, "/api/v1/identity/sessions/")
		if r.Method == http.MethodGet {
			sess, err := h.svc.GetSession(ctx, meta.TenantID, sid)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			if sess == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("session not found"))
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, sess, sess.Version)
			return nil
		}
		if r.Method == http.MethodDelete {
			if err := h.svc.RevokeSession(ctx, meta.TenantID, sid, "admin_revoke"); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"revoked": true, "sessionId": sid}, 0)
			return nil
		}
		writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusMethodNotAllowed, errors.NewValidationError("method not allowed"))
		return nil
	})
}

func (h *IdentityHandler) HandleCITrust(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ci_trust.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			id := strings.TrimSpace(r.URL.Query().Get("id"))
			item, err := h.svc.GetCITrust(ctx, meta.TenantID, id)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, item, 0)
			return nil
		}
		var trust contracts.CITrustPolicy
		if err := decodeClosedJSON(r, &trust); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		trust.TenantID = effectiveTenant(meta, trust.TenantID)
		created, err := h.svc.RegisterCITrust(ctx, trust)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, created, created.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleCITrustByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ci_trust.item.handler", func(ctx context.Context) error {
		trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/identity/ci-trust/")
		if strings.HasSuffix(trimmed, ":approve") && r.Method == http.MethodPost {
			id := strings.TrimSuffix(trimmed, ":approve")
			var req approveByIDRequest
			_ = decodeClosedJSON(r, &req)
			ver := req.ExpectedVersion
			if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
				ver = v
			}
			approved, err := h.svc.ApproveCITrust(ctx, effectiveTenant(meta, req.TenantID), id, effectiveActor(meta, req.Approver), ver)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, approved, approved.Version)
			return nil
		}
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/ci-trust/")
		if r.Method == http.MethodGet {
			item, err := h.svc.GetCITrust(ctx, meta.TenantID, id)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			if item == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("ci-trust not found"))
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, item, item.Version)
			return nil
		}
		if r.Method == http.MethodDelete {
			var expected int64
			if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
				expected = v
			}
			if err := h.svc.RevokeCITrust(ctx, meta.TenantID, id, effectiveActor(meta, ""), expected); err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"revoked": true, "id": id}, 0)
			return nil
		}
		writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusMethodNotAllowed, errors.NewValidationError("method not allowed"))
		return nil
	})
}

func (h *IdentityHandler) HandleTokensExchange(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.tokens.exchange.handler", func(ctx context.Context) error {
		var req contracts.TokenExchangeRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		req.TenantID = effectiveTenant(meta, req.TenantID)
		res, err := h.svc.ExchangeToken(ctx, req)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, res, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleMFAStepUp(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.mfa.step_up.handler", func(ctx context.Context) error {
		var req mfaStepUpRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		if err := h.svc.RecordMFAStepUp(ctx, effectiveTenant(meta, req.TenantID), req.SessionID, req.AMR); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"steppedUp": true, "sessionId": req.SessionID}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleBreakglassActivate(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.breakglass.activate.handler", func(ctx context.Context) error {
		var req breakglassRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		if err := h.svc.ActivateBreakglass(ctx, effectiveTenant(meta, req.TenantID), req.HolderOne, req.HolderTwo, req.Reason); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, map[string]any{"activated": true}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleWorkloadIdentities(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.workload_identities.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			appName := strings.TrimSpace(r.URL.Query().Get("appName"))
			envUID := strings.TrimSpace(r.URL.Query().Get("envUid"))
			b, err := h.svc.ResolveWorkloadIdentity(ctx, meta.TenantID, appName, envUID)
			if err != nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
				return nil
			}
			if b == nil {
				writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("workload identity binding not found"))
				return nil
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, b, b.Version)
			return nil
		}
		var b contracts.WorkloadIdentityBinding
		if err := decodeClosedJSON(r, &b); err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
			return nil
		}
		b.TenantID = effectiveTenant(meta, b.TenantID)
		saved, err := h.svc.RegisterWorkloadIdentity(ctx, b)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleAuditLogs(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.audit_logs.handler", func(ctx context.Context) error {
		events, err := h.svc.ListAuditEvents(ctx, meta.TenantID)
		if err != nil {
			writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			return nil
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), meta, http.StatusOK, events, 0)
		return nil
	})
}
