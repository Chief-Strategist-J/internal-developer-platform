/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION REST ROUTER (V.3 role 01, API Instruction 3)

1. Purpose:
   - Mounts the run endpoints (paths from shared constants, mirrored in config/endpoints.yaml) behind RBAC and
     idempotency middleware when supplied. Reads need infrastructure:read, everything that changes state needs
     infrastructure:write.
2. Invariants:
   - Zero business logic; route paths stay in step with contracts/openapi/v1.yaml.
   - Zero inline comments below this header.
*/

package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	errOperatorOnly = "allocation runs are limited to the platform operator tenant"
	errRunNotFound  = "allocation run not found"
)

type CostAllocationRouter struct {
	operator    string
	handler     *CostAllocationHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewCostAllocationRouter(handler *CostAllocationHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware, operatorTenantID string) *CostAllocationRouter {
	return &CostAllocationRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM, operator: operatorTenantID}
}

func (r *CostAllocationRouter) operatorOnly(denied *errors.ApplicationError, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		subject := middleware.GetSubjectFromContext(req.Context())
		if r.rbacMiddle != nil && (r.operator == "" || subject == nil || subject.TenantID != r.operator) {
			middleware.WriteProblem(w, req, denied.StatusCode, denied.CanonicalCode, denied.Message)
			return
		}
		next(w, req)
	}
}

func (r *CostAllocationRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *CostAllocationRouter) wrapUnsafe(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *CostAllocationRouter) RegisterRoutes(mux *http.ServeMux) {
	forbidden, hidden := errors.NewForbiddenError(errOperatorOnly), errors.NewNotFoundError(errRunNotFound)
	create := r.guard(authz.ActionWrite, r.operatorOnly(forbidden, r.wrapUnsafe(constants.EndpointCostAllocationRuns, r.handler.HandleCreateRun)))
	read := r.guard(authz.ActionRead, r.operatorOnly(hidden, r.handler.HandleRunSubresource))
	write := r.guard(authz.ActionWrite, r.operatorOnly(hidden, r.wrapUnsafe(constants.EndpointCostAllocationRunsPrefix, r.handler.HandleRunSubresource)))
	list := r.guard(authz.ActionRead, r.handler.HandleListLines)
	mux.HandleFunc(constants.EndpointCostAllocationRuns, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			list(w, req)
			return
		}
		if req.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
			return
		}
		create(w, req)
	})
	mux.HandleFunc(constants.EndpointCostAllocationRunsPrefix, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			read(w, req)
			return
		}
		write(w, req)
	})
}

func (r *CostAllocationRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointCostAllocationRuns, Handler: http.HandlerFunc(r.handler.HandleCreateRun)},
		{Method: http.MethodGet, Pattern: constants.EndpointCostAllocationRuns, Handler: http.HandlerFunc(r.handler.HandleListLines)},
		{Method: http.MethodGet, Pattern: constants.EndpointCostAllocationRunsPrefix + "{id}", Handler: http.HandlerFunc(r.handler.HandleRunSubresource)},
	}
}
