package restv1

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (h *RBACHandler) roleCaller(w http.ResponseWriter, r *http.Request) (rbacContracts.Subject, bool) {
	sub := rbacContracts.SubjectFromAuthzContext(middleware.GetSubjectFromContext(r.Context()))
	if sub == nil || sub.TenantID == "" {
		h.emitFailureWithStatus(w, r, http.StatusUnauthorized, constants.ErrCodeUnauthenticated, "authenticated tenant principal is required")
		return rbacContracts.Subject{}, false
	}
	return *sub, true
}

func (h *RBACHandler) roleVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.Header.Get(constants.HeaderIfMatch))
	if raw == "" {
		h.emitFailureWithStatus(w, r, http.StatusPreconditionRequired, constants.ErrCodePreconditionRequired, "If-Match header is required")
		return 0, false
	}
	version, err := strconv.ParseInt(strings.Trim(raw, `"`), 10, 64)
	if err != nil {
		h.emitFailureWithStatus(w, r, http.StatusPreconditionFailed, constants.ErrCodePreconditionFailed, "If-Match is not a role version")
		return 0, false
	}
	return version, true
}

func (h *RBACHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	matrix, err := h.rbacSvc.RoleMatrix(r.Context(), caller)
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, matrix)
}

func (h *RBACHandler) CreateRole(w http.ResponseWriter, r *http.Request) {
	h.saveRole(w, r, "", 0, http.StatusCreated)
}

func (h *RBACHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	version, ok := h.roleVersion(w, r)
	if !ok {
		return
	}
	h.saveRole(w, r, roleNameFromPath(r), version, http.StatusOK)
}

func (h *RBACHandler) saveRole(w http.ResponseWriter, r *http.Request, name rbacContracts.RoleName, version int64, status int) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	var req rbacContracts.SaveRoleRequest
	if err := h.decodeClosedJSON(r, &req); err != nil {
		h.emitFailure(w, r, sharedErrors.NewValidationError("malformed request payload"), time.Now())
		return
	}
	role, err := h.rbacSvc.SaveRole(r.Context(), caller, name, version, req)
	if err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, role.Version))
	middleware.WriteSuccessEnvelope(w, r, status, role)
}

func (h *RBACHandler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.roleCaller(w, r)
	if !ok {
		return
	}
	version, ok := h.roleVersion(w, r)
	if !ok {
		return
	}
	if err := h.rbacSvc.DeleteRole(r.Context(), caller, roleNameFromPath(r), version); err != nil {
		h.emitFailure(w, r, err, time.Now())
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]string{"status": "role deleted"})
}

func roleNameFromPath(r *http.Request) rbacContracts.RoleName {
	return rbacContracts.RoleName(strings.TrimPrefix(r.URL.Path, constants.EndpointAuthRolesPrefix))
}
