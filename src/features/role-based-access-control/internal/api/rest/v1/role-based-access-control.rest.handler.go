/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC REST HANDLER (feature-files.md §2.1 COMPLIANT)

1. Public Functions:
  - IssueToken, GetCallerIdentity, RevokeSession, EvaluatePolicy, Authorize,
    ValidateRoleHierarchy, RequestJITAccess, ListActiveGrants, RevokeJITAccess,
    BindUserRole, UnbindUserRole, GetUserRoles.
  - Every handler follows: withSpan -> decode -> schema validate -> dispatch service -> emitSuccess/emitFailure -> completeRequest.

2. Private Functions (grouped by purpose):
  - decoding: decodeClosedJSON, extractSubjectIDFromRequest, extractGrantIDFromRequest
  - encoding: emitSuccess, emitFailure, buildResponseMeta
  - completion: completeRequest

3. Invariants:
  - Zero business logic in handler.
  - Zero mid-function inline comments.
  - Headers set before WriteHeader.
*/
package restv1

import (
	"context"
	stdErrors "errors"
	"net/http"
	"strings"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacService "internal-developer-platform/src/features/role-based-access-control/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const rbacHandlerSpanPrefix = "rbac.handler"

type RBACHandler struct {
	rbacSvc *rbacService.RBACService
}

func NewRBACHandler(s *rbacService.RBACService) *RBACHandler {
	return &RBACHandler{rbacSvc: s}
}

func (h *RBACHandler) IssueToken(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".issue_token", func(ctx context.Context) error {
		start := time.Now()
		if err := h.rbacSvc.VerifyTokenIssuanceAccess(ctx, r.Header.Get(constants.HeaderXBootstrapSecret), r.Header.Get(constants.HeaderAuthorization)); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusUnauthorized, err)
			return err
		}
		var req rbacContracts.IssueTokenRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := rbacContracts.ValidateIssueTokenInput(req); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		return h.completeIssueToken(w, r, ctx, req, start)
	})
}

func (h *RBACHandler) completeIssueToken(w http.ResponseWriter, r *http.Request, ctx context.Context, req rbacContracts.IssueTokenRequest, start time.Time) error {
	ttl := 2 * time.Hour
	if req.TTLSeconds > 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
	}
	sub := rbacContracts.SubjectFromIssueTokenAPI(req, time.Now().Add(ttl))
	if err := h.resolveRoles(w, r, ctx, &sub, start); err != nil {
		return err
	}
	if err := h.rbacSvc.AuthorizeTokenGrant(ctx, r.Header.Get(constants.HeaderXBootstrapSecret), r.Header.Get(constants.HeaderAuthorization), sub); err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, r.URL.Path, statusOf(err), err)
		return err
	}
	token, err := h.rbacSvc.IssueApprovedToken(ctx, sub)
	if err != nil {
		h.emitFailure(w, r, sharedErrors.NewInternalError("failed to issue token", err), start)
		h.completeRequest(ctx, r.URL.Path, http.StatusInternalServerError, err)
		return err
	}
	respData := rbacContracts.IssueTokenResponse{
		AccessToken: token, TokenType: strings.TrimSpace(constants.BearerPrefix),
		ExpiresIn: int64(ttl.Seconds()), SubjectID: sub.ID, TenantID: sub.TenantID, Roles: sub.Roles,
	}
	h.emitSuccess(w, r, http.StatusOK, respData, start)
	h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
	return nil
}

func (h *RBACHandler) resolveRoles(w http.ResponseWriter, r *http.Request, ctx context.Context, sub *rbacContracts.Subject, start time.Time) error {
	if len(sub.Roles) > 0 {
		return nil
	}
	roles, err := h.rbacSvc.GetUserRoles(ctx, sub.TenantID, sub.ID)
	if err != nil {
		h.emitFailure(w, r, sharedErrors.NewInternalError("failed to resolve subject roles", err), start)
		h.completeRequest(ctx, r.URL.Path, http.StatusInternalServerError, err)
		return err
	}
	sub.Roles = roles
	return nil
}

func (h *RBACHandler) GetCallerIdentity(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".get_caller_identity", func(ctx context.Context) error {
		start := time.Now()
		sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(ctx))
		if sub == nil {
			err := sharedErrors.NewUnauthorizedError("unauthenticated session")
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusUnauthorized, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, rbacContracts.CallerIdentityToAPI(*sub), start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".revoke_session", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.RevokeSessionRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := rbacContracts.ValidateRevokeSessionInput(req); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		return h.executeRevokeSession(w, r, ctx, req, start)
	})
}

func (h *RBACHandler) executeRevokeSession(w http.ResponseWriter, r *http.Request, ctx context.Context, req rbacContracts.RevokeSessionRequest, start time.Time) error {
	if req.SubjectID != "" {
		if err := h.rbacSvc.RevokeSubject(ctx, req.SubjectID); err != nil {
			h.emitFailure(w, r, sharedErrors.NewInternalError("failed to revoke subject", err), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusInternalServerError, err)
			return err
		}
	}
	if req.JTI != "" {
		if err := h.rbacSvc.RevokeJTI(ctx, req.JTI); err != nil {
			h.emitFailure(w, r, sharedErrors.NewInternalError("failed to revoke jti", err), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusInternalServerError, err)
			return err
		}
	}
	h.emitSuccess(w, r, http.StatusOK, map[string]string{"status": "revocation acknowledged"}, start)
	h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
	return nil
}

func (h *RBACHandler) EvaluatePolicy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".evaluate_policy", func(ctx context.Context) error {
		start := time.Now()
		sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(ctx))
		if sub == nil {
			err := sharedErrors.NewUnauthorizedError("unauthenticated")
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusUnauthorized, err)
			return err
		}
		var req rbacContracts.EvaluatePolicyRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		err := h.rbacSvc.Authorize(ctx, *sub, req.TargetTenantID, req.Resource, req.Action)
		granted := err == nil
		reason := "permission granted"
		if err != nil {
			reason = err.Error()
		}
		h.emitSuccess(w, r, http.StatusOK, rbacContracts.EvaluationResult{Granted: granted, Reason: reason}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".authorize", func(ctx context.Context) error {
		start := time.Now()
		sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(ctx))
		if sub == nil {
			err := sharedErrors.NewUnauthorizedError("unauthenticated")
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusUnauthorized, err)
			return err
		}
		return h.decodeAndAuthorize(w, r, ctx, *sub, start)
	})
}

func (h *RBACHandler) decodeAndAuthorize(w http.ResponseWriter, r *http.Request, ctx context.Context, sub rbacContracts.Subject, start time.Time) error {
	var req rbacContracts.EvaluatePolicyRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
		h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
		return err
	}
	if err := rbacContracts.ValidateEvaluatePolicyInput(req); err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
		return err
	}
	decision, err := h.rbacSvc.AuthorizeWithContext(ctx, rbacContracts.EvaluationRequestFromAPI(sub, req))
	if err != nil {
		h.emitDecisionDenied(w, r, decision, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
		return err
	}
	h.emitSuccess(w, r, http.StatusOK, decision, start)
	h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
	return nil
}

func (h *RBACHandler) ValidateRoleHierarchy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".validate_role_hierarchy", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.ValidateRoleHierarchyRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := h.rbacSvc.ValidateRoleHierarchy(ctx, req.Edges); err != nil {
			h.emitFailureWithStatus(w, r, http.StatusUnprocessableEntity, constants.ErrCodeValidationFailed, err.Error())
			h.completeRequest(ctx, r.URL.Path, http.StatusUnprocessableEntity, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, rbacContracts.ValidateRoleHierarchyResponse{Valid: true, Message: "role hierarchy DAG is valid"}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) RequestJITAccess(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".request_jit_access", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.AccessGrantRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		result, err := h.grantAsApprover(ctx, req)
		if err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusCreated, result, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusCreated, nil)
		return nil
	})
}

func (h *RBACHandler) grantAsApprover(ctx context.Context, req rbacContracts.AccessGrantRequest) (*rbacContracts.AccessGrantRecord, error) {
	sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(ctx))
	if sub == nil {
		return nil, sharedErrors.NewUnauthorizedError("unauthenticated")
	}
	return h.rbacSvc.ApproveJITAccess(ctx, *sub, req)
}

func (h *RBACHandler) ListActiveGrants(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".list_active_grants", func(ctx context.Context) error {
		start := time.Now()
		tenantID := resolveAuthorizedTenant(r, "")
		if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		subjectID := r.URL.Query().Get("subjectId")
		pageReq, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+tenantID, "subjectId="+subjectID))
		if pErr != nil {
			h.emitFailure(w, r, pErr, start)
			h.completeRequest(ctx, r.URL.Path, statusOf(pErr), pErr)
			return pErr
		}
		grants, err := h.rbacSvc.ListActiveGrantsWithCursor(ctx, tenantID, subjectID, pageReq.LastID, pageReq.Limit+1)
		if err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), pageReq, grants, func(g rbacContracts.AccessGrantRecord) string { return g.ID })
		h.emitSuccess(w, pagedReq, http.StatusOK, paged, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) RevokeJITAccess(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".revoke_jit_access", func(ctx context.Context) error {
		start := time.Now()
		tenantID := resolveAuthorizedTenant(r, "")
		if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		grantID := extractGrantIDFromRequest(r)
		if err := h.rbacSvc.RevokeJITAccess(ctx, tenantID, grantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, map[string]string{"status": "grant revoked"}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) BindUserRole(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".bind_user_role", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.BindUserRoleRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := middleware.VerifyPrincipalMatch(r, req.TenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		return h.executeBindUserRole(w, r, ctx, req, start)
	})
}

func (h *RBACHandler) executeBindUserRole(w http.ResponseWriter, r *http.Request, ctx context.Context, req rbacContracts.BindUserRoleRequest, start time.Time) error {
	req.TenantID = resolveAuthorizedTenant(r, req.TenantID)
	if err := rbacContracts.ValidateBindUserRoleInput(req); err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
		return err
	}
	record := rbacContracts.UserBindingRecord{
		SubjectID: req.SubjectID, TenantID: req.TenantID, RoleName: req.RoleName, CreatedAt: time.Now().UTC(),
	}
	if err := h.rbacSvc.BindUserRole(ctx, record); err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusConflict, err)
		return err
	}
	h.emitSuccess(w, r, http.StatusCreated, record, start)
	h.completeRequest(ctx, r.URL.Path, http.StatusCreated, nil)
	return nil
}

func (h *RBACHandler) UnbindUserRole(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".unbind_user_role", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.UnbindUserRoleRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := middleware.VerifyPrincipalMatch(r, req.TenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		req.TenantID = resolveAuthorizedTenant(r, req.TenantID)
		if err := rbacContracts.ValidateUnbindUserRoleInput(req); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := h.rbacSvc.UnbindUserRole(ctx, req.TenantID, req.SubjectID, req.RoleName); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusNotFound, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, map[string]string{"status": "user role unbound"}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) GetUserRoles(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".get_user_roles", func(ctx context.Context) error {
		start := time.Now()
		tenantID := resolveAuthorizedTenant(r, "")
		if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		subjectID := extractSubjectIDFromRequest(r)
		roles, err := h.rbacSvc.GetUserRoles(ctx, tenantID, subjectID)
		if err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, rbacContracts.UserBindingsResponse{SubjectID: subjectID, TenantID: tenantID, Roles: roles}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func (h *RBACHandler) ClaimExclusiveRoleBinding(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".claim_exclusive_role_binding", func(ctx context.Context) error {
		start := time.Now()
		var req rbacContracts.BindUserRoleRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := middleware.VerifyPrincipalMatch(r, req.TenantID); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusForbidden, err)
			return err
		}
		req.TenantID = resolveAuthorizedTenant(r, req.TenantID)
		if err := rbacContracts.ValidateBindUserRoleInput(req); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusBadRequest, err)
			return err
		}
		if err := h.rbacSvc.ClaimExclusiveRoleBinding(ctx, req.TenantID, req.SubjectID, req.RoleName); err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, r.URL.Path, http.StatusConflict, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, map[string]string{"status": "exclusive role binding claimed"}, start)
		h.completeRequest(ctx, r.URL.Path, http.StatusOK, nil)
		return nil
	})
}

func resolveAuthorizedTenant(r *http.Request, _ string) string {
	if sub := middleware.GetSubjectFromContext(r.Context()); sub != nil {
		return sub.TenantID
	}
	return ""
}

func (h *RBACHandler) decodeClosedJSON(r *http.Request, dst interface{}) error {
	status, code, err := middleware.DecodeStrictJSON(r, dst)
	if err == nil {
		return nil
	}
	return &sharedErrors.ApplicationError{
		StatusCode:    status,
		CanonicalCode: code,
		Message:       err.Error(),
	}
}

func extractSubjectIDFromRequest(r *http.Request) string {
	subjectID := r.URL.Query().Get("subjectId")
	if subjectID != "" {
		return subjectID
	}
	trimmed := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) >= 5 {
		return parts[len(parts)-1]
	}
	return ""
}

func extractGrantIDFromRequest(r *http.Request) string {
	trimmed := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) >= 5 {
		return parts[len(parts)-2]
	}
	return ""
}

func (h *RBACHandler) emitSuccess(w http.ResponseWriter, r *http.Request, status int, data interface{}, _ time.Time) {
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

func (h *RBACHandler) emitDecisionDenied(w http.ResponseWriter, r *http.Request, decision rbacContracts.EvaluationResult, _ time.Time) {
	middleware.WriteProblem(w, r, http.StatusForbidden, constants.ErrCodeForbidden, decision.Reason)
}

func statusOf(err error) int {
	var appErr *sharedErrors.ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode
	}
	return http.StatusBadRequest
}

func (h *RBACHandler) emitFailure(w http.ResponseWriter, r *http.Request, err error, _ time.Time) {
	statusCode := http.StatusInternalServerError
	errCode := constants.ErrCodeInternalError
	message := "internal server error"
	var appErr *sharedErrors.ApplicationError
	if stdErrors.As(err, &appErr) {
		statusCode = appErr.StatusCode
		errCode = appErr.CanonicalCode
		message = appErr.Message
	} else if err != nil {
		statusCode = http.StatusBadRequest
		errCode = constants.ErrCodeValidationFailed
		message = err.Error()
	}
	h.emitFailureWithStatus(w, r, statusCode, errCode, message)
}

func (h *RBACHandler) emitFailureWithStatus(w http.ResponseWriter, r *http.Request, status int, errCode string, message string) {
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		w.Header().Set(constants.HeaderRetryAfter, "1")
	}
	middleware.WriteProblem(w, r, status, errCode, message)
}

func (h *RBACHandler) completeRequest(ctx context.Context, route string, status int, err error) {
	if err != nil {
		observability.GetLogger().Warn(ctx, "rbac http request failed",
			observability.String("route", route),
			observability.Int("status", status),
			observability.String("error", err.Error()),
		)
		return
	}
	observability.GetLogger().Info(ctx, "rbac http request completed",
		observability.String("route", route),
		observability.Int("status", status),
	)
}

func (h *RBACHandler) EvaluateSidecarPDP(w http.ResponseWriter, r *http.Request) {
	start := time.Now().UTC()
	ctx, span := observability.GetTracer().StartSpan(r.Context(), "RBACHandler.EvaluateSidecarPDP")
	defer span.End()

	var req rbacContracts.EvaluationRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailure(w, r, sharedErrors.NewValidationError(err.Error()), start)
		h.completeRequest(ctx, constants.EndpointRBACSidecarEvaluate, http.StatusBadRequest, err)
		return
	}

	decision, err := h.rbacSvc.EvaluateWithSidecarPDP(ctx, req)
	if err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, constants.EndpointRBACSidecarEvaluate, http.StatusInternalServerError, err)
		return
	}
	if !decision.Granted {
		h.emitDecisionDenied(w, r, decision, start)
		h.completeRequest(ctx, constants.EndpointRBACSidecarEvaluate, http.StatusForbidden, nil)
		return
	}
	h.emitSuccess(w, r, http.StatusOK, decision, start)
	h.completeRequest(ctx, constants.EndpointRBACSidecarEvaluate, http.StatusOK, nil)
}

type leastPrivilegeAnalyzeRequest struct {
	Roles      map[rbacContracts.RoleName][]rbacContracts.Permission `json:"roles"`
	Usage      []rbacContracts.PermissionUsageRecord                 `json:"usage"`
	StaleHours int                                                   `json:"staleHours"`
}

func (h *RBACHandler) AnalyzeLeastPrivilege(w http.ResponseWriter, r *http.Request) {
	start := time.Now().UTC()
	ctx, span := observability.GetTracer().StartSpan(r.Context(), "RBACHandler.AnalyzeLeastPrivilege")
	defer span.End()

	var req leastPrivilegeAnalyzeRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailure(w, r, sharedErrors.NewValidationError(err.Error()), start)
		h.completeRequest(ctx, constants.EndpointRBACLeastPrivilege, http.StatusBadRequest, err)
		return
	}

	staleWindow := time.Duration(req.StaleHours) * time.Hour
	if staleWindow <= 0 {
		staleWindow = 24 * time.Hour
	}
	report := h.rbacSvc.AnalyzeLeastPrivilege(req.Roles, req.Usage, staleWindow)
	h.emitSuccess(w, r, http.StatusOK, report, start)
	h.completeRequest(ctx, constants.EndpointRBACLeastPrivilege, http.StatusOK, nil)
}

type ebpfEnforceRequest struct {
	Event  rbacContracts.EBPFHookEvent  `json:"event"`
	Policy rbacContracts.EBPFHookPolicy `json:"policy"`
}

type leastPrivilegePruneResponse struct {
	PrunedRoles map[rbacContracts.RoleName][]rbacContracts.Permission `json:"prunedRoles"`
	Report      rbacContracts.LeastPrivilegeReport                    `json:"report"`
}

func (h *RBACHandler) PruneLeastPrivilege(w http.ResponseWriter, r *http.Request) {
	start := time.Now().UTC()
	ctx, span := observability.GetTracer().StartSpan(r.Context(), "RBACHandler.PruneLeastPrivilege")
	defer span.End()

	var req leastPrivilegeAnalyzeRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailureWithStatus(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "malformed request payload")
		h.completeRequest(ctx, constants.EndpointRBACLeastPrivPrune, http.StatusBadRequest, err)
		return
	}

	staleWindow := time.Duration(req.StaleHours) * time.Hour
	if staleWindow <= 0 {
		staleWindow = 24 * time.Hour
	}
	pruned, report := h.rbacSvc.PruneUnusedPermissions(ctx, req.Roles, req.Usage, staleWindow)
	h.emitSuccess(w, r, http.StatusOK, leastPrivilegePruneResponse{
		PrunedRoles: pruned,
		Report:      report,
	}, start)
	h.completeRequest(ctx, constants.EndpointRBACLeastPrivPrune, http.StatusOK, nil)
}

func (h *RBACHandler) EnforceEBPFHook(w http.ResponseWriter, r *http.Request) {
	start := time.Now().UTC()
	ctx, span := observability.GetTracer().StartSpan(r.Context(), "RBACHandler.EnforceEBPFHook")
	defer span.End()

	var req ebpfEnforceRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailureWithStatus(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "malformed request payload")
		h.completeRequest(ctx, constants.EndpointRBACEBPFEnforce, http.StatusBadRequest, err)
		return
	}

	if err := h.rbacSvc.EnforceEBPFHook(ctx, req.Event, req.Policy); err != nil {
		h.emitFailure(w, r, err, start)
		h.completeRequest(ctx, constants.EndpointRBACEBPFEnforce, http.StatusForbidden, err)
		return
	}
	h.emitSuccess(w, r, http.StatusOK, map[string]bool{"allowed": true}, start)
	h.completeRequest(ctx, constants.EndpointRBACEBPFEnforce, http.StatusOK, nil)
}

func (h *RBACHandler) EvaluateTaskLease(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".evaluate_task_lease", func(ctx context.Context) error {
		start := time.Now().UTC()
		var req rbacContracts.TaskExecutionLeaseRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			valErr := sharedErrors.NewValidationError("malformed request payload")
			h.emitFailureWithStatus(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "malformed request payload")
			h.completeRequest(ctx, constants.EndpointRBACLeasesEvaluate, http.StatusBadRequest, valErr)
			return valErr
		}

		res, err := h.rbacSvc.EvaluateTaskLease(ctx, req)
		if err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, constants.EndpointRBACLeasesEvaluate, http.StatusUnauthorized, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, res, start)
		h.completeRequest(ctx, constants.EndpointRBACLeasesEvaluate, http.StatusOK, nil)
		return nil
	})
}

type asyncJobDriftRequest struct {
	SubjectID           string `json:"subjectId"`
	JTI                 string `json:"jti"`
	RawToken            string `json:"rawToken"`
	QueueLatencySeconds int64  `json:"queueLatencySeconds"`
}

func (h *RBACHandler) EvaluateAsyncJobDrift(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".evaluate_async_job_drift", func(ctx context.Context) error {
		start := time.Now().UTC()
		var req asyncJobDriftRequest
		if err := h.decodeClosedJSON(r, &req); err != nil {
			valErr := sharedErrors.NewValidationError("malformed request payload")
			h.emitFailureWithStatus(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "malformed request payload")
			h.completeRequest(ctx, constants.EndpointRBACJobsEvaluateDrift, http.StatusBadRequest, valErr)
			return valErr
		}

		res, err := h.rbacSvc.EvaluateAsyncJobDriftWithOIDC(ctx, req.SubjectID, req.JTI, req.RawToken, time.Duration(req.QueueLatencySeconds)*time.Second)
		if err != nil {
			h.emitFailure(w, r, err, start)
			h.completeRequest(ctx, constants.EndpointRBACJobsEvaluateDrift, http.StatusForbidden, err)
			return err
		}
		h.emitSuccess(w, r, http.StatusOK, res, start)
		h.completeRequest(ctx, constants.EndpointRBACJobsEvaluateDrift, http.StatusOK, nil)
		return nil
	})
}

type streamingSessionCloser struct {
	cancel context.CancelFunc
}

func (c *streamingSessionCloser) Close() error {
	c.cancel()
	return nil
}

func (h *RBACHandler) StreamTerminalSession(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), rbacHandlerSpanPrefix+".stream_terminal_session", func(ctx context.Context) error {
		sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(ctx))
		if sub == nil {
			err := sharedErrors.NewUnauthorizedError("unauthenticated session")
			h.emitFailure(w, r, err, time.Now().UTC())
			h.completeRequest(ctx, constants.EndpointRBACSessionsStream, http.StatusUnauthorized, err)
			return err
		}
		h.runTerminalSSEStream(w, ctx, sub)
		return nil
	})
}

func (h *RBACHandler) runTerminalSSEStream(w http.ResponseWriter, ctx context.Context, sub *rbacContracts.Subject) {
	expiresAt := sub.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = time.Now().UTC().Add(30 * time.Minute)
	}
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sessionID := sub.ID + ":" + sub.JTI + ":" + time.Now().UTC().Format(time.RFC3339Nano)
	h.rbacSvc.TrackStreamingSession(sessionID, sub.ID, sub.JTI, &streamingSessionCloser{cancel: cancel}, expiresAt)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if flusher, ok := w.(http.Flusher); ok {
		_, _ = w.Write([]byte("event: connected\ndata: {\"sessionId\":\"" + sessionID + "\"}\n\n"))
		flusher.Flush()
	}
	<-streamCtx.Done()
	h.completeRequest(ctx, constants.EndpointRBACSessionsStream, http.StatusOK, nil)
}
