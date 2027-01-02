/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT REST API (V.3 role 15)

 1. Role:
    - Routes and handlers of /api/v1/server-deployment; reads need infrastructure:read, writes infrastructure:write.
 2. Invariants:
    - Tenant and actor come from the verified principal; bodies are closed schema; POST requires an Idempotency-Key.
*/
package restv1

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func actor(w http.ResponseWriter, r *http.Request) (contracts.Actor, bool) {
	sub := middleware.GetSubjectFromContext(r.Context())
	tenant, ok := middleware.PrincipalTenant(r)
	if !ok || sub == nil {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required"))
		return contracts.Actor{}, false
	}
	return contracts.Actor{TenantID: tenant, ID: sub.ID}, true
}

func reply[T any](status int, fn func(context.Context, contracts.Actor, string) (T, error)) http.HandlerFunc {
	next := replyQuery(status, fn)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.RawQuery != "" {
			middleware.WriteDomainError(w, r, sharedErrors.NewValidationError("this route takes no query parameters"), http.StatusBadRequest)
			return
		}
		next(w, r)
	}
}

// replyQuery is reply for the GET routes that declare query parameters.
func replyQuery[T any](status int, fn func(context.Context, contracts.Actor, string) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		out, err := fn(r.Context(), a, r.PathValue(contracts.PathID))
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		middleware.WriteSuccessEnvelope(w, r, status, out)
	}
}

func body[Req, T any](status int, fn func(context.Context, contracts.Actor, string, Req) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if st, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, st, code, err.Error())
			return
		}
		reply(status, func(ctx context.Context, a contracts.Actor, id string) (T, error) { return fn(ctx, a, id, req) })(w, r)
	}
}

func remove(fn func(context.Context, contracts.Actor, string) error) http.HandlerFunc {
	return reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (map[string]string, error) {
		return map[string]string{"id": id}, fn(ctx, a, id)
	})
}

func (rt *Router) startDiscovery(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	if r.ContentLength != 0 {
		var none struct{}
		if st, code, err := middleware.DecodeStrictJSON(r, &none); err != nil {
			middleware.WriteProblem(w, r, st, code, err.Error())
			return
		}
	}
	job, err := rt.svc.Discover(r.Context(), a, r.PathValue(contracts.PathID))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	w.Header().Set(constants.HeaderLocation, r.URL.Path+"/"+job.ID)
	middleware.WriteSuccessEnvelope(w, withNext(r, job.Status), http.StatusAccepted, job)
}

// withNext names the operations the job's state allows (AG-04).
func withNext(r *http.Request, status string) *http.Request {
	ops := map[string][]string{
		contracts.DiscoveryRunning:   {"serverDeployment_getDiscovery"},
		contracts.DiscoverySucceeded: {"serverDeployment_getInventory", "serverDeployment_discoverServer"},
		contracts.DiscoveryFailed:    {"serverDeployment_testServer", "serverDeployment_retryDiscovery"},
		contracts.DiscoveryCancelled: {"serverDeployment_retryDiscovery"},
	}
	return middleware.WithNextOperations(r, ops[status])
}

func (rt *Router) validateDiscovery(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	if _, err := rt.svc.ValidateDiscovery(r.Context(), a.TenantID, r.PathValue(contracts.PathID)); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	middleware.WriteSuccessEnvelope(w, middleware.WithNextOperations(r, []string{"serverDeployment_discoverServer"}), http.StatusOK, map[string]bool{"valid": true})
}

func (rt *Router) listDiscoveries(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	serverID := r.PathValue(contracts.PathID)
	page, ok := pageRequest(w, r, serverID)
	if !ok {
		return
	}
	jobs, err := rt.svc.Discoveries(r.Context(), a.TenantID, serverID, page.LastID, page.Limit+1)
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	jobs, r = middleware.FinalizeCursorPage(r, page, jobs, func(j contracts.DiscoveryJob) string { return j.ID })
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, jobs)
}

func pageRequest(w http.ResponseWriter, r *http.Request, filter string) (middleware.PageRequest, bool) {
	for name := range r.URL.Query() {
		if name != "limit" && name != "cursor" {
			middleware.WriteDomainError(w, r, sharedErrors.NewValidationError("unknown query parameter: "+strings.ToValidUTF8(name, "")).AtQuery(name), http.StatusBadRequest)
			return middleware.PageRequest{}, false
		}
	}
	page, err := middleware.ParsePageRequest(r, middleware.BuildFilterHash(filter))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return page, false
	}
	return page, true
}

type pageFn[T any] func(context.Context, contracts.Actor, string, string, int) ([]T, error)

func paged[T any](fn pageFn[T], id func(T) string) http.HandlerFunc {
	return pagedAs(fn, id, func(items []T, _ bool) any { return items })
}

// pagedList keeps the {items, truncated} shape of the routes that answered with it before paging.
func pagedList[T any](fn pageFn[T], id func(T) string) http.HandlerFunc {
	return pagedAs(fn, id, func(items []T, more bool) any { return contracts.Page[T]{Items: items, Truncated: more} })
}

func pagedAs[T any](fn pageFn[T], id func(T) string, shape func([]T, bool) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		page, ok := pageRequest(w, r, r.URL.Path)
		if !ok {
			return
		}
		items, err := fn(r.Context(), a, r.PathValue(contracts.PathID), page.LastID, page.Limit+1)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		// A deleted cursor row matches nothing, which must not read as the end of the list.
		if len(items) == 0 && page.LastID != "" {
			middleware.WriteDomainError(w, r, sharedErrors.NewCursorInvalidError("restart the listing without a cursor"), http.StatusBadRequest)
			return
		}
		more := len(items) > page.Limit
		items, r = middleware.FinalizeCursorPage(r, page, items, id)
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, shape(items, more))
	}
}

func etag(w http.ResponseWriter, version int64) {
	w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, version))
}

func writePlan(w http.ResponseWriter, r *http.Request, status int, plan contracts.Plan) {
	next := map[string][]string{
		contracts.PlanDraft:     {"serverDeployment_approveMonitoringPlan", "serverDeployment_modifyMonitoringPlan", "serverDeployment_rejectMonitoringPlan"},
		contracts.PlanApproved:  {"serverDeployment_executeMonitoringPlan", "serverDeployment_rejectMonitoringPlan"},
		contracts.PlanExecuting: {"serverDeployment_getMonitoringPlanExecution"},
		contracts.PlanExecuted:  {"serverDeployment_rollbackMonitoringPlan"},
		contracts.PlanFailed:    {"serverDeployment_rollbackMonitoringPlan"},
	}
	etag(w, plan.Version)
	middleware.WriteSuccessEnvelope(w, middleware.WithNextOperations(r, next[plan.Status]), status, plan)
}

// decode reads a closed body; an empty body is allowed only where nothing is required.
func decode(w http.ResponseWriter, r *http.Request, dst any, optional bool) bool {
	if optional && r.ContentLength == 0 {
		return true
	}
	if st, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		middleware.WriteProblem(w, r, st, code, err.Error())
		return false
	}
	return true
}

func valid(w http.ResponseWriter, r *http.Request) {
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, map[string]bool{"valid": true})
}

// draft answers a route that created a plan.
func draft(w http.ResponseWriter, r *http.Request, plan contracts.Plan) {
	w.Header().Set(constants.HeaderLocation, contracts.PathPlans+"/"+plan.ID)
	writePlan(w, r, http.StatusCreated, plan)
}

func ok200[T any](w http.ResponseWriter, r *http.Request, out T) {
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, out)
}

func created201[T any](w http.ResponseWriter, r *http.Request, out T) {
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, out)
}

// onPlan loads the plan, matches If-Match and runs one transition.
func (rt *Router) onPlan(status int, dry bool, fn func(context.Context, contracts.Actor, contracts.Plan) (contracts.Plan, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		plan, err := rt.svc.Plan(r.Context(), a.TenantID, r.PathValue(contracts.PathID))
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		if !dry && !middleware.RequireIfMatch(w, r, plan.Version) {
			return
		}
		plan, err = fn(r.Context(), a, plan)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		if dry {
			valid(w, r)
			return
		}
		if status == http.StatusAccepted {
			w.Header().Set(constants.HeaderLocation, contracts.PathPlans+"/"+plan.ID+"/execution")
		}
		writePlan(w, r, status, plan)
	}
}

// view serves one read of an installed component.
func view[T any](kind string, fn func(context.Context, contracts.Actor, string, string) (T, error)) http.HandlerFunc {
	return reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (T, error) { return fn(ctx, a, kind, id) })
}
