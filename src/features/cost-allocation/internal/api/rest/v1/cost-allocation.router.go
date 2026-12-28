/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION REST ROUTER (V.3 role 01, API Instruction 3)

1. Purpose:
   - Mounts the run endpoints (paths from shared constants, mirrored in config/endpoints.yaml) behind RBAC and
     idempotency middleware when supplied. Reads need infrastructure:read, everything that changes state needs
     infrastructure:write.
2. Invariants:
   - Zero business logic; route paths stay in step with src/api/contracts/openapi/v1.yaml.
   - Zero inline comments below this header.
*/

package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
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
	operator     string
	handler      *CostAllocationHandler
	cloudHandler *CloudCostHandler
	rbacMiddle   *middleware.RBACMiddleware
	idempMiddle  *middleware.IdempotencyMiddleware
}

func NewCostAllocationRouter(handler *CostAllocationHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware, operatorTenantID string) *CostAllocationRouter {
	return &CostAllocationRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM, operator: operatorTenantID}
}

func (r *CostAllocationRouter) SetCloudHandler(ch *CloudCostHandler) {
	r.cloudHandler = ch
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
	if r.cloudHandler != nil {
		r.registerCloudRoutes(mux)
	}
}

func (r *CostAllocationRouter) registerCloudRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointCloudCostsOverview, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"get_cloud_overview", r.cloudHandler.HandleGetOverview)))
	mux.HandleFunc(constants.EndpointCloudCostsAccounts, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"list_cloud_by_account", r.cloudHandler.HandleListByAccount)))
	mux.HandleFunc(constants.EndpointCloudCostsProjects, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"list_cloud_by_project", r.cloudHandler.HandleListByProject)))
	mux.HandleFunc(constants.EndpointCloudCostsResources, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"list_cloud_by_resource", r.cloudHandler.HandleListByResource)))
	mux.HandleFunc(constants.EndpointCloudCostsServices, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"list_cloud_by_service", r.cloudHandler.HandleListByService)))
	mux.HandleFunc(constants.EndpointCloudCostsTrends, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"get_cloud_trend", r.cloudHandler.HandleGetTrend)))
	mux.HandleFunc(constants.EndpointCloudCostsForecasts, r.guardRead(instrument.TracedHandler(contracts.SpanAPIPrefix+"get_cloud_forecast", r.cloudHandler.HandleGetForecast)))
	r.registerBudgetRoutes(mux)
}

func (r *CostAllocationRouter) guardRead(h http.HandlerFunc) http.HandlerFunc {
	return r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		h(w, req)
	}))
}

func (r *CostAllocationRouter) registerBudgetRoutes(mux *http.ServeMux) {
	listH := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, instrument.TracedHandler(contracts.SpanAPIPrefix+"list_budgets", r.cloudHandler.HandleListBudgets)))
	createH := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointCloudCostsBudgets, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, instrument.TracedHandler(contracts.SpanAPIPrefix+"create_budget", r.cloudHandler.HandleCreateBudget))))
	mux.HandleFunc(constants.EndpointCloudCostsBudgets, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			listH(w, req)
		case http.MethodPost:
			createH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	patchH := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointCloudCostsBudgetByID, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, instrument.TracedHandler(contracts.SpanAPIPrefix+"update_budget", r.cloudHandler.HandleUpdateBudget))))
	delH := r.guard(authz.ActionWrite, r.wrapUnsafe(constants.EndpointCloudCostsBudgetByID, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, instrument.TracedHandler(contracts.SpanAPIPrefix+"delete_budget", r.cloudHandler.HandleDeleteBudget))))
	mux.HandleFunc(constants.EndpointCloudCostsBudgetByID, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPatch:
			patchH(w, req)
		case http.MethodDelete:
			delH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodPatch, http.MethodDelete)
		}
	})
}

func (r *CostAllocationRouter) KernelRoutes() []kernel.Route {
	routes := []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointCostAllocationRuns, Handler: http.HandlerFunc(r.handler.HandleCreateRun)},
		{Method: http.MethodGet, Pattern: constants.EndpointCostAllocationRuns, Handler: http.HandlerFunc(r.handler.HandleListLines)},
		{Method: http.MethodGet, Pattern: constants.EndpointCostAllocationRunsPrefix + "{id}", Handler: http.HandlerFunc(r.handler.HandleRunSubresource)},
	}
	if r.cloudHandler == nil {
		return routes
	}
	return append(routes,
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsOverview, Handler: http.HandlerFunc(r.cloudHandler.HandleGetOverview)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsAccounts, Handler: http.HandlerFunc(r.cloudHandler.HandleListByAccount)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsProjects, Handler: http.HandlerFunc(r.cloudHandler.HandleListByProject)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsResources, Handler: http.HandlerFunc(r.cloudHandler.HandleListByResource)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsServices, Handler: http.HandlerFunc(r.cloudHandler.HandleListByService)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsTrends, Handler: http.HandlerFunc(r.cloudHandler.HandleGetTrend)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsForecasts, Handler: http.HandlerFunc(r.cloudHandler.HandleGetForecast)},
		kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointCloudCostsBudgets, Handler: http.HandlerFunc(r.cloudHandler.HandleListBudgets)},
		kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointCloudCostsBudgets, Handler: http.HandlerFunc(r.cloudHandler.HandleCreateBudget)},
		kernel.Route{Method: http.MethodPatch, Pattern: constants.EndpointCloudCostsBudgetByID, Handler: http.HandlerFunc(r.cloudHandler.HandleUpdateBudget)},
		kernel.Route{Method: http.MethodDelete, Pattern: constants.EndpointCloudCostsBudgetByID, Handler: http.HandlerFunc(r.cloudHandler.HandleDeleteBudget)},
	)
}
