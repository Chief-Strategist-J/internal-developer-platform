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
	stderrors "errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/utils"
)

type IdentityHandler struct {
	svc *service.IdentityService
}

func NewIdentityHandler(svc *service.IdentityService) *IdentityHandler {
	return &IdentityHandler{svc: svc}
}

func extractIngressMeta(r *http.Request) utils.IngressMetadata {
	meta := middleware.ExtractIngressMetadata(r)
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil && sub.TenantID != "" {
		meta.TenantID = sub.TenantID
		meta.UserID = sub.ID
		return meta
	}
	tenantID := meta.TenantID
	if tenantID == "" {
		tenantID = strings.TrimSpace(r.URL.Query().Get("tenantId"))
	}
	meta.TenantID = tenantID
	return meta
}

type oidcSessionUserPayload struct {
	Session     contracts.IdentitySession `json:"session"`
	User        contracts.IdentityUser    `json:"user"`
	AccessToken string                    `json:"accessToken,omitempty"`
	IDToken     string                    `json:"idToken,omitempty"`
	// RefreshToken goes to the portal server only, which keeps it in an HttpOnly cookie.
	RefreshToken string `json:"refreshToken,omitempty"`
}

type sessionRevokedPayload struct {
	Revoked   bool   `json:"revoked"`
	SessionID string `json:"sessionId"`
}

type acceptedPayload struct {
	Accepted bool `json:"accepted"`
}

type processedPayload struct {
	Processed bool `json:"processed"`
}

type suspendedItemPayload struct {
	Suspended bool   `json:"suspended"`
	ID        string `json:"id"`
}

type userSuspendedStatusPayload struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type revokedItemPayload struct {
	Revoked bool   `json:"revoked"`
	ID      string `json:"id"`
}

type reconcileCountPayload struct {
	SuspendedCount int `json:"suspendedCount"`
}

type mfaStepUpPayload struct {
	SteppedUp bool   `json:"steppedUp"`
	SessionID string `json:"sessionId"`
}

type activatedPayload struct {
	Activated bool `json:"activated"`
}

func writeEnvelopeSuccess[T any](w http.ResponseWriter, r *http.Request, status int, data T, etagVersion int64) {
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteVersionedSuccessEnvelope(w, r, status, data, etagVersion)
}

func writeEnvelopeError(w http.ResponseWriter, r *http.Request, _ utils.IngressMetadata, statusOverride int, err error) error {
	status, code, msg := resolveEnvelopeErrorDetails(statusOverride, err)
	logHandlerEnvelopeError(r, status, msg)
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
	middleware.WriteProblem(w, r, status, code, msg)
	return err
}

func resolveEnvelopeErrorDetails(statusOverride int, err error) (int, string, string) {
	status, code, msg := mapIdentityErrStatus(err)
	if statusOverride > 0 && status != http.StatusUnsupportedMediaType {
		status = statusOverride
		if statusOverride == http.StatusPreconditionFailed {
			code = "PRECONDITION_FAILED"
		} else if statusOverride == http.StatusMethodNotAllowed {
			code = "METHOD_NOT_ALLOWED"
		}
	}
	return status, code, msg
}

func mapIdentityErrStatus(err error) (int, string, string) {
	if appErr, ok := errors.AsApplicationError(err); ok {
		return appErr.StatusCode, appErr.CanonicalCode, appErr.Message
	}
	switch {
	case errors.IsNotFoundError(err):
		return http.StatusNotFound, "NOT_FOUND", err.Error()
	case errors.IsConflictError(err):
		return http.StatusConflict, "STATE_CONFLICT", err.Error()
	case errors.IsUnauthorizedError(err):
		return http.StatusUnauthorized, "UNAUTHENTICATED", err.Error()
	case errors.IsForbiddenError(err):
		return http.StatusForbidden, "FORBIDDEN", err.Error()
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error"
	}
}

func logHandlerEnvelopeError(r *http.Request, status int, msg string) {
	level, label := observability.LogLevelWarn, "identity-integration handler client error"
	if status >= 500 {
		level, label = observability.LogLevelError, "identity-integration handler server error"
	}
	instrument.Log(r.Context(), level, label,
		observability.String("error", msg), observability.Int("http.status_code", status),
		observability.String("http.method", r.Method), observability.String("http.path", r.URL.Path),
	)
}

func decodeClosedJSON[T any](r *http.Request, dst *T) error {
	status, code, err := middleware.DecodeStrictJSON(r, dst)
	if err == nil {
		return nil
	}
	return &errors.ApplicationError{
		StatusCode:    status,
		CanonicalCode: code,
		Message:       err.Error(),
	}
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
	TenantID     string `json:"tenantId"`
	IssuerURL    string `json:"issuerUrl"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirectUri"`
	PKCEVerifier string `json:"pkceVerifier"`
	State        string `json:"state,omitempty"`
}

type sessionRefRequest struct {
	RefreshToken string `json:"refreshToken,omitempty"`
	TenantID     string `json:"tenantId"`
	SessionID    string `json:"sessionId"`
	Reason       string `json:"reason"`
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
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		http.SetCookie(w, &http.Cookie{
			Name:     constants.CookieOIDCState,
			Value:    res.State,
			Path:     "/",
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   constants.OIDCStateTTLSeconds,
		})
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, res, 0)
		return nil
	}, attribute.String("tenant.id", meta.TenantID))
}

func (h *IdentityHandler) HandleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.oidc.callback.handler", func(ctx context.Context) error {
		var req oidcCallbackRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := validateOIDCCookieState(r, req.State); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if meta.TenantID != "" && req.TenantID != "" && meta.TenantID != req.TenantID {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewTenantMismatchError("The tenant in the request body differs from the request's tenant."))
		}
		return h.completeOIDCCallbackResponse(ctx, w, r, meta, req)
	}, attribute.String("tenant.id", meta.TenantID))
}

func firstNonEmpty(primary, fallback string) string {
	if v := strings.TrimSpace(primary); v != "" {
		return v
	}
	return strings.TrimSpace(fallback)
}

func validateOIDCCookieState(r *http.Request, state string) error {
	if c, cErr := r.Cookie(constants.CookieOIDCState); cErr == nil && strings.TrimSpace(c.Value) != "" {
		if state == "" || c.Value != state {
			return errors.NewValidationError("CSRF violation: OIDC pre-session cookie state mismatch")
		}
	}
	return nil
}

func (h *IdentityHandler) completeOIDCCallbackResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, req oidcCallbackRequest) error {
	callback := contracts.OIDCCallbackRequest{
		TenantID: firstNonEmpty(meta.TenantID, req.TenantID), IssuerURL: req.IssuerURL, Code: req.Code,
		RedirectURI: req.RedirectURI, PKCEVerifier: req.PKCEVerifier, State: req.State,
	}
	sess, usr, err := h.svc.CompleteOIDCCallbackWithToken(ctx, callback)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	http.SetCookie(w, &http.Cookie{
		Name: constants.CookieIdentitySession, Value: sess.ID, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, Expires: sess.ExpiresAt,
	})
	token, err := h.svc.PortalToken(ctx, callback, usr, sess.ID)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, sessionPayload(sess, usr, token), usr.Version)
	return nil
}

// sessionPayload adds the ID token (the sign-out hint) only alongside a portal token.
func sessionPayload(sess contracts.IdentitySession, usr contracts.IdentityUser, token string) oidcSessionUserPayload {
	out := oidcSessionUserPayload{Session: sess, User: usr, AccessToken: token}
	if token != "" {
		out.IDToken = sess.IDToken
		out.RefreshToken = sess.RefreshToken
	}
	return out
}

func (h *IdentityHandler) HandleSessionsRefresh(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.refresh.handler", func(ctx context.Context) error {
		var req sessionRefRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if meta.TenantID != "" && req.TenantID != "" && meta.TenantID != req.TenantID {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewTenantMismatchError("The tenant in the request body differs from the request's tenant."))
		}
		sess, usr, token, err := h.svc.RefreshSession(ctx, effectiveTenant(meta, req.TenantID), req.SessionID, req.RefreshToken)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, sessionPayload(sess, usr, token), usr.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSessionsLogout(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.logout.handler", func(ctx context.Context) error {
		var req sessionRefRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		reason := req.Reason
		if reason == "" {
			reason = "user_logout"
		}
		sess, err := h.svc.GetSession(ctx, effectiveTenant(meta, req.TenantID), req.SessionID)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		if !maySignOut(r, sess) {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("session not found"))
		}
		if err := h.svc.RevokeSession(ctx, effectiveTenant(meta, req.TenantID), req.SessionID, reason); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, sessionRevokedPayload{Revoked: true, SessionID: req.SessionID}, 0)
		return nil
	})
}

func decodeSignalRequest(r *http.Request, defaultSource string) (contracts.SignalEvent, error) {
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
		return decodeFormSignal(r, defaultSource)
	}
	if strings.HasPrefix(ct, "application/secevent+jwt") || strings.HasPrefix(ct, "application/jwt") {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if err != nil {
			return contracts.SignalEvent{}, stderrors.Join(errors.NewValidationError("failed to read JWT signal payload"), instrument.FromExternal(err))
		}
		return contracts.SignalEvent{RawToken: strings.TrimSpace(string(raw)), Source: defaultSource}, nil
	}
	var sig contracts.SignalEvent
	if err := decodeClosedJSON(r, &sig); err != nil {
		return contracts.SignalEvent{}, err
	}
	if sig.Source == "" {
		sig.Source = defaultSource
	}
	return sig, nil
}

func decodeFormSignal(r *http.Request, defaultSource string) (contracts.SignalEvent, error) {
	if err := r.ParseForm(); err != nil {
		return contracts.SignalEvent{}, stderrors.Join(errors.NewValidationError("malformed form signal payload"), instrument.FromExternal(err))
	}
	return contracts.SignalEvent{
		LogoutToken: r.FormValue("logout_token"),
		Token:       r.FormValue("token"),
		Source:      defaultSource,
	}, nil
}

func (h *IdentityHandler) HandleOIDCBackchannelLogout(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.oidc.backchannel_logout.handler", func(ctx context.Context) error {
		sig, err := decodeSignalRequest(r, "oidc-backchannel-logout")
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := h.svc.IngestSecuritySignal(ctx, meta.TenantID, sig); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, acceptedPayload{Accepted: true}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSSFEvents(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ssf.events.handler", func(ctx context.Context) error {
		sig, err := decodeSignalRequest(r, "ssf-receiver")
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := h.svc.IngestSecuritySignal(ctx, meta.TenantID, sig); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusAccepted, processedPayload{Processed: true}, 0)
		return nil
	})
}

type pagedIdentityListSpec[T any] struct {
	filterHash string
	load       func(cursor string, limit int) ([]T, error)
	idFn       func(T) string
}

func writePagedIdentityList[T any](w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, spec pagedIdentityListSpec[T]) error {
	pageReq, pErr := middleware.ParsePageRequest(r, spec.filterHash)
	if pErr != nil {
		return writeEnvelopeError(w, r, meta, http.StatusBadRequest, pErr)
	}
	items, err := spec.load(pageReq.LastID, pageReq.Limit+1)
	if err != nil {
		return writeEnvelopeError(w, r, meta, 0, err)
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, items, spec.idFn)
	writeEnvelopeSuccess(w, pagedReq, http.StatusOK, paged, 0)
	return nil
}

func (h *IdentityHandler) HandleSCIMUsers(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.users.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.IdentityUser]{
				filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
				load: func(c string, l int) ([]contracts.IdentityUser, error) {
					return h.svc.ListUsersPage(ctx, meta.TenantID, c, l)
				},
				idFn: func(u contracts.IdentityUser) string { return u.ID },
			})
		}
		var u contracts.IdentityUser
		if err := decodeClosedJSON(r, &u); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		u.TenantID = effectiveTenant(meta, u.TenantID)
		saved, err := h.svc.SCIMSyncUser(ctx, u)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMUserByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.user_item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/scim/v2/Users/")
		if r.Method == http.MethodGet {
			return h.getUserByIDResponse(ctx, w, r, meta, id)
		}
		if r.Method == http.MethodDelete {
			return h.deleteSCIMUserResponse(ctx, w, r, meta, id)
		}
		return h.upsertSCIMUserResponse(ctx, w, r, meta, id)
	})
}

func (h *IdentityHandler) getUserByIDResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	usr, err := h.svc.GetUserByID(ctx, meta.TenantID, id)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	if usr == nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("user not found"))
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, usr, usr.Version)
	return nil
}

func (h *IdentityHandler) deleteSCIMUserResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	expected, _ := parseIfMatchVersion(meta.IfMatch)
	if err := h.svc.SuspendUser(ctx, contracts.SuspendUserRequest{
		TenantID: meta.TenantID, UserID: id, Actor: effectiveActor(meta, ""), Reason: "scim_delete", ExpectedVersion: expected,
	}); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, suspendedItemPayload{Suspended: true, ID: id}, 0)
	return nil
}

func (h *IdentityHandler) upsertSCIMUserResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	var u contracts.IdentityUser
	if err := decodeClosedJSON(r, &u); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
	}
	u.TenantID = effectiveTenant(meta, u.TenantID)
	u.ID = id
	saved, err := h.svc.SCIMSyncUser(ctx, u)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, saved, saved.Version)
	return nil
}

func (h *IdentityHandler) HandleSCIMGroups(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.groups.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.GroupRoleMapping]{
				filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
				load: func(c string, l int) ([]contracts.GroupRoleMapping, error) {
					return h.svc.ListGroupMappingsPage(ctx, meta.TenantID, c, l)
				},
				idFn: func(m contracts.GroupRoleMapping) string { return m.ID },
			})
		}
		var req scimGroupRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		res, err := h.svc.SyncSCIMGroup(ctx, effectiveTenant(meta, req.TenantID), req.GroupID, req.DisplayName)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, res, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleSCIMGroupByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.scim.group_item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/scim/v2/Groups/")
		res, err := h.svc.SyncSCIMGroup(ctx, meta.TenantID, id, id)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, res, 0)
		return nil
	})
}

// maySignOut lets anyone end their own session; ending someone else's needs auth write.
func maySignOut(r *http.Request, sess *contracts.IdentitySession) bool {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || sess == nil {
		return false
	}
	if sess.UserID == sub.ID || contracts.PrincipalID(sess.Issuer, sess.Subject) == sub.ID || middleware.IsPlatformPrincipal(r) {
		return true
	}
	for _, p := range sub.Permissions {
		if p.Resource == authz.ResourceAuth && p.Action == authz.ActionWrite {
			return true
		}
	}
	return false
}

func (h *IdentityHandler) HandleReconcileTrigger(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.reconcile.trigger.handler", func(ctx context.Context) error {
		var req reconcileTriggerRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		suspended, err := h.svc.TriggerReconciliation(ctx, effectiveTenant(meta, req.TenantID), req.Roster)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, reconcileCountPayload{SuspendedCount: suspended}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleGroupMappings(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.group_mappings.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.GroupRoleMapping]{
				filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
				load: func(c string, l int) ([]contracts.GroupRoleMapping, error) {
					return h.svc.ListGroupMappingsPage(ctx, meta.TenantID, c, l)
				},
				idFn: func(m contracts.GroupRoleMapping) string { return m.ID },
			})
		}
		var mp contracts.GroupRoleMapping
		if err := decodeClosedJSON(r, &mp); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		mp.TenantID = effectiveTenant(meta, mp.TenantID)
		mp.CreatedBy = effectiveActor(meta, "")
		created, err := h.svc.CreateGroupMapping(ctx, mp)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, created, created.Version)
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
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, revokedItemPayload{Revoked: true, ID: id}, 0)
			return nil
		}
		middleware.WriteMethodNotAllowed(w, r, http.MethodDelete)
		return nil
	})
}

func (h *IdentityHandler) HandleGroupMappingsApprove(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.group_mappings.approve.handler", func(ctx context.Context) error {
		var req approveByIDRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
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
			return writeEnvelopeError(w, r.WithContext(ctx), meta, statusOverride, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, res, res.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleProviders(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.providers.list.handler", func(ctx context.Context) error {
		return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.IdentityIssuer]{
			filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
			load: func(c string, l int) ([]contracts.IdentityIssuer, error) {
				return h.svc.ListIssuersPage(ctx, meta.TenantID, c, l)
			},
			idFn: func(iss contracts.IdentityIssuer) string { return iss.ID },
		})
	})
}

func (h *IdentityHandler) HandleIssuers(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.issuers.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.IdentityIssuer]{
				filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
				load: func(c string, l int) ([]contracts.IdentityIssuer, error) {
					return h.svc.ListIssuersPage(ctx, meta.TenantID, c, l)
				},
				idFn: func(iss contracts.IdentityIssuer) string { return iss.ID },
			})
		}
		var iss contracts.IdentityIssuer
		if err := decodeClosedJSON(r, &iss); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		iss.TenantID = effectiveTenant(meta, iss.TenantID)
		saved, err := h.svc.RegisterIssuer(ctx, iss)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleUserByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.users.item.handler", func(ctx context.Context) error {
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/users/")
		switch r.Method {
		case http.MethodGet:
			return h.getUserByIDResponse(ctx, w, r, meta, id)
		case http.MethodDelete:
			return h.deleteUserResponse(ctx, w, r, meta, id)
		case http.MethodPatch:
			return h.patchUserResponse(ctx, w, r, meta, id)
		default:
			middleware.WriteMethodNotAllowed(w, r, http.MethodDelete, http.MethodGet, http.MethodPatch)
			return nil
		}
	})
}

func (h *IdentityHandler) deleteUserResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	ver, _ := parseIfMatchVersion(meta.IfMatch)
	if err := h.svc.SuspendUser(ctx, contracts.SuspendUserRequest{
		TenantID: meta.TenantID, UserID: id, Actor: effectiveActor(meta, ""), Reason: "user_deleted", ExpectedVersion: ver,
	}); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, suspendedItemPayload{Suspended: true, ID: id}, 0)
	return nil
}

func (h *IdentityHandler) patchUserResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	ifVer, hasIfMatch := parseIfMatchVersion(meta.IfMatch)
	if !hasIfMatch {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusPreconditionRequired, errors.NewPreconditionRequiredError("If-Match header with numeric ETag version required for PATCH"))
	}
	var req userPatchRequest
	if err := decodeClosedJSON(r, &req); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
	}
	usr, err := h.svc.GetUserByID(ctx, meta.TenantID, id)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	if usr == nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("user not found"))
	}
	if usr.Version != ifVer {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusPreconditionFailed, errors.NewConflictError("ETag mismatch"))
	}
	return h.applyUserPatchTransition(ctx, w, r, meta, userPatchInput{id: id, req: req, ifVer: ifVer})
}

type userPatchInput struct {
	id    string
	req   userPatchRequest
	ifVer int64
}

func (h *IdentityHandler) applyUserPatchTransition(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, in userPatchInput) error {
	if strings.EqualFold(in.req.Status, string(contracts.UserStatusActive)) {
		updated, err := h.svc.ApproveUser(ctx, meta.TenantID, in.id, effectiveActor(meta, ""), in.ifVer)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, updated, updated.Version)
		return nil
	}
	if err := h.svc.SuspendUser(ctx, contracts.SuspendUserRequest{
		TenantID: meta.TenantID, UserID: in.id, Actor: effectiveActor(meta, ""), Reason: in.req.Reason, ExpectedVersion: in.ifVer,
	}); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, userSuspendedStatusPayload{ID: in.id, Status: "SUSPENDED"}, in.ifVer+1)
	return nil
}

func (h *IdentityHandler) HandleUsersApprove(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.users.approve.handler", func(ctx context.Context) error {
		var req approveByIDRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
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
			return writeEnvelopeError(w, r.WithContext(ctx), meta, statusOverride, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, updated, updated.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleSessions(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.list.handler", func(ctx context.Context) error {
		userID := strings.TrimSpace(r.URL.Query().Get("userId"))
		return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.IdentitySession]{
			filterHash: middleware.BuildFilterHash("tenantId="+meta.TenantID, "userId="+userID),
			load: func(c string, l int) ([]contracts.IdentitySession, error) {
				return h.svc.ListUserSessionsPage(ctx, meta.TenantID, userID, c, l)
			},
			idFn: func(s contracts.IdentitySession) string { return s.ID },
		})
	})
}

func (h *IdentityHandler) HandleSessionByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.sessions.item.handler", func(ctx context.Context) error {
		sid := extractPathSegment(r.URL.Path, "/api/v1/identity/sessions/")
		if r.Method == http.MethodGet {
			sess, err := h.svc.GetSession(ctx, meta.TenantID, sid)
			if err != nil {
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			}
			if sess == nil {
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("session not found"))
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, sess, sess.Version)
			return nil
		}
		if r.Method == http.MethodDelete {
			if err := h.svc.RevokeSession(ctx, meta.TenantID, sid, "admin_revoke"); err != nil {
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, sessionRevokedPayload{Revoked: true, SessionID: sid}, 0)
			return nil
		}
		middleware.WriteMethodNotAllowed(w, r, http.MethodDelete, http.MethodGet)
		return nil
	})
}

func (h *IdentityHandler) writeCITrusts(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata) error {
	ctx := r.Context()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		return writePagedIdentityList(w, r, meta, pagedIdentityListSpec[contracts.CITrustPolicy]{
			filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
			load: func(c string, l int) ([]contracts.CITrustPolicy, error) {
				return h.svc.ListCITrustsPage(ctx, meta.TenantID, c, l)
			},
			idFn: func(t contracts.CITrustPolicy) string { return t.ID },
		})
	}
	item, err := h.svc.GetCITrust(ctx, meta.TenantID, id)
	if err != nil {
		return writeEnvelopeError(w, r, meta, 0, err)
	}
	writeEnvelopeSuccess(w, r, http.StatusOK, item, 0)
	return nil
}

func (h *IdentityHandler) HandleCITrust(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ci_trust.handler", func(ctx context.Context) error {
		if r.Method == http.MethodGet {
			return h.writeCITrusts(w, r.WithContext(ctx), meta)
		}
		var trust contracts.CITrustPolicy
		if err := decodeClosedJSON(r, &trust); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		trust.TenantID = effectiveTenant(meta, trust.TenantID)
		created, err := h.svc.RegisterCITrust(ctx, trust)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, created, created.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleCITrustByID(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.ci_trust.item.handler", func(ctx context.Context) error {
		trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/identity/ci-trust/")
		if strings.HasSuffix(trimmed, ":approve") && r.Method == http.MethodPost {
			return h.approveCITrustResponse(ctx, w, r, meta, strings.TrimSuffix(trimmed, ":approve"))
		}
		id := extractPathSegment(r.URL.Path, "/api/v1/identity/ci-trust/")
		switch r.Method {
		case http.MethodGet:
			return h.getCITrustResponse(ctx, w, r, meta, id)
		case http.MethodDelete:
			return h.deleteCITrustResponse(ctx, w, r, meta, id)
		default:
			middleware.WriteMethodNotAllowed(w, r, http.MethodDelete, http.MethodGet, http.MethodPost)
			return nil
		}
	})
}

func (h *IdentityHandler) approveCITrustResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	var req approveByIDRequest
	if r.ContentLength != 0 {
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
	}
	ver := req.ExpectedVersion
	if v, ok := parseIfMatchVersion(meta.IfMatch); ok {
		ver = v
	}
	approved, err := h.svc.ApproveCITrust(ctx, effectiveTenant(meta, req.TenantID), id, effectiveActor(meta, req.Approver), ver)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, approved, approved.Version)
	return nil
}

func (h *IdentityHandler) getCITrustResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	item, err := h.svc.GetCITrust(ctx, meta.TenantID, id)
	if err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	if item == nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("ci-trust not found"))
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, item, item.Version)
	return nil
}

func (h *IdentityHandler) deleteCITrustResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, id string) error {
	expected, _ := parseIfMatchVersion(meta.IfMatch)
	if err := h.svc.RevokeCITrust(ctx, meta.TenantID, id, effectiveActor(meta, ""), expected); err != nil {
		return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
	}
	writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, revokedItemPayload{Revoked: true, ID: id}, 0)
	return nil
}

func (h *IdentityHandler) HandleTokensExchange(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.tokens.exchange.handler", func(ctx context.Context) error {
		var req contracts.TokenExchangeRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		req.TenantID = effectiveTenant(meta, req.TenantID)
		res, err := h.svc.ExchangeToken(ctx, req)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, res, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleMFAStepUp(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.mfa.step_up.handler", func(ctx context.Context) error {
		var req mfaStepUpRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := h.svc.RecordMFAStepUp(ctx, effectiveTenant(meta, req.TenantID), req.SessionID, req.AMR); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, mfaStepUpPayload{SteppedUp: true, SessionID: req.SessionID}, 0)
		return nil
	})
}

func (h *IdentityHandler) HandleBreakglassActivate(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.breakglass.activate.handler", func(ctx context.Context) error {
		var req breakglassRequest
		if err := decodeClosedJSON(r, &req); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		if err := h.svc.ActivateBreakglass(ctx, effectiveTenant(meta, req.TenantID), req.HolderOne, req.HolderTwo, req.Reason); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, activatedPayload{Activated: true}, 0)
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
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
			}
			if b == nil {
				return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, errors.NewNotFoundError("workload identity binding not found"))
			}
			writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusOK, b, b.Version)
			return nil
		}
		var b contracts.WorkloadIdentityBinding
		if err := decodeClosedJSON(r, &b); err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, http.StatusBadRequest, err)
		}
		b.TenantID = effectiveTenant(meta, b.TenantID)
		saved, err := h.svc.RegisterWorkloadIdentity(ctx, b)
		if err != nil {
			return writeEnvelopeError(w, r.WithContext(ctx), meta, 0, err)
		}
		writeEnvelopeSuccess(w, r.WithContext(ctx), http.StatusCreated, saved, saved.Version)
		return nil
	})
}

func (h *IdentityHandler) HandleAuditLogs(w http.ResponseWriter, r *http.Request) {
	meta := extractIngressMeta(r)
	_ = instrument.Span(r.Context(), "identity.audit_logs.handler", func(ctx context.Context) error {
		return writePagedIdentityList(w, r.WithContext(ctx), meta, pagedIdentityListSpec[contracts.IdentityAuditEvent]{
			filterHash: middleware.BuildFilterHash("tenantId=" + meta.TenantID),
			load: func(c string, l int) ([]contracts.IdentityAuditEvent, error) {
				return h.svc.ListAuditEventsPage(ctx, meta.TenantID, c, l)
			},
			idFn: func(e contracts.IdentityAuditEvent) string { return e.ID },
		})
	})
}
