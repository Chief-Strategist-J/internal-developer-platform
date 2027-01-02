/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CHANGE, POLICY AND SETTINGS HANDLERS

  - Network change decisions, app traffic policy and the portal-owned delivery settings.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func changeID(c contracts.NetworkChange) string { return c.ID }

func (h *RoutingHandler) changes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.service.Changes(r.Context(), scopeOf(r),
		ports.ChangeFilter{State: q.Get("state"), ClusterID: q.Get("cluster"), ResourceID: q.Get("resource")})
	page(w, r, items, changeID, err)
}

func (h *RoutingHandler) history(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Changes(r.Context(), scopeOf(r), ports.ChangeFilter{ResourceID: r.PathValue(pathID)})
	page(w, r, items, changeID, err)
}

func (h *RoutingHandler) change(w http.ResponseWriter, r *http.Request) {
	change, err := h.service.Change(r.Context(), scopeOf(r), r.PathValue(pathID))
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, change, change.Version)
}

func (h *RoutingHandler) changeStatus(w http.ResponseWriter, r *http.Request) {
	c, err := h.service.Change(r.Context(), scopeOf(r), r.PathValue(pathID))
	respond(w, r, contracts.NetworkChangeStatus{ChangeID: c.ID, State: c.State, FailureCode: c.FailureCode, UpdatedAt: c.UpdatedAt}, err)
}

func (h *RoutingHandler) diff(w http.ResponseWriter, r *http.Request) {
	diff, err := h.service.Diff(r.Context(), scopeOf(r), r.PathValue(pathID))
	respond(w, r, diff, err)
}

func (h *RoutingHandler) planned(w http.ResponseWriter, r *http.Request) (contracts.NetworkChange, string, bool) {
	change, err := h.service.Change(r.Context(), scopeOf(r), r.PathValue(pathID))
	if err != nil {
		fail(w, r, err)
		return change, "", false
	}
	request := contracts.PlanHashRequest{}
	ok := decode(w, r, &request)
	return change, request.PlanHash, ok
}

func (h *RoutingHandler) approve(w http.ResponseWriter, r *http.Request) {
	change, hash, ok := h.planned(w, r)
	if !ok || !middleware.RequireIfMatch(w, r, change.Version) {
		return
	}
	if _, err := h.service.Approve(r.Context(), scopeOf(r), change, hash); err != nil {
		fail(w, r, err)
		return
	}
	h.change(w, r)
}

func (h *RoutingHandler) apply(w http.ResponseWriter, r *http.Request) {
	change, hash, ok := h.planned(w, r)
	if !ok {
		return
	}
	accepted, err := h.service.Apply(r.Context(), scopeOf(r), change, hash)
	accept(w, r, accepted, err)
}

func (h *RoutingHandler) rollback(w http.ResponseWriter, r *http.Request) {
	change, err := h.service.Change(r.Context(), scopeOf(r), r.PathValue(pathID))
	if err != nil {
		fail(w, r, err)
		return
	}
	accepted, err := h.service.Rollback(r.Context(), scopeOf(r), change)
	accept(w, r, accepted, err)
}

func environment(w http.ResponseWriter, r *http.Request) (string, bool) {
	env := r.URL.Query().Get(queryEnv)
	if env == "" {
		fail(w, r, sharedErrors.NewValidationError("environment is required").At("environment"))
	}
	return env, env != ""
}

func (h *RoutingHandler) policy(w http.ResponseWriter, r *http.Request) {
	env, ok := environment(w, r)
	if !ok {
		return
	}
	policy, err := h.service.Policy(r.Context(), scopeOf(r), r.PathValue(pathApp), env)
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, policy, policy.Version)
}

func (h *RoutingHandler) policyHistory(w http.ResponseWriter, r *http.Request) {
	env, ok := environment(w, r)
	if !ok {
		return
	}
	items, err := h.service.PolicyHistory(r.Context(), scopeOf(r), r.PathValue(pathApp), env)
	page(w, r, items, changeID, err)
}

func (h *RoutingHandler) putPolicy(w http.ResponseWriter, r *http.Request) {
	env, ok := environment(w, r)
	if !ok {
		return
	}
	scope := scopeOf(r)
	policy, err := h.service.Policy(r.Context(), scope, r.PathValue(pathApp), env)
	if app, isApp := sharedErrors.AsApplicationError(err); isApp && app.StatusCode == http.StatusNotFound {
		policy, err = h.service.NewPolicy(scope, r.PathValue(pathApp), env), nil
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	request := contracts.PutAppTrafficPolicyRequest{}
	if !middleware.RequireIfMatch(w, r, policy.Version) || !decode(w, r, &request) {
		return
	}
	policy.ClusterID, policy.Namespace, policy.Host = request.ClusterID, request.Namespace, request.Host
	policy.TimeoutMs, policy.Retries, policy.LbAlgorithm = request.TimeoutMs, request.Retries, request.LbAlgorithm
	policy.CircuitBreaker = request.CircuitBreaker
	accepted, err := h.service.PutPolicy(r.Context(), scope, policy)
	accept(w, r, accepted, err)
}

type policyEdit func(*contracts.AppTrafficPolicy)

func (h *RoutingHandler) patchPolicy(prepare func(http.ResponseWriter, *http.Request) (policyEdit, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		env, ok := environment(w, r)
		if !ok {
			return
		}
		policy, err := h.service.Policy(r.Context(), scopeOf(r), r.PathValue(pathApp), env)
		if err != nil {
			fail(w, r, err)
			return
		}
		if !middleware.RequireIfMatch(w, r, policy.Version) {
			return
		}
		edit, ok := prepare(w, r)
		if !ok {
			return
		}
		accepted, err := h.service.PatchPolicy(r.Context(), scopeOf(r), policy, edit)
		accept(w, r, accepted, err)
	}
}

func timeoutEdit(w http.ResponseWriter, r *http.Request) (policyEdit, bool) {
	request := contracts.PutTimeoutRequest{}
	ok := decode(w, r, &request)
	return func(p *contracts.AppTrafficPolicy) { p.TimeoutMs = request.TimeoutMs }, ok
}

func retriesEdit(w http.ResponseWriter, r *http.Request) (policyEdit, bool) {
	request := contracts.Retries{}
	ok := decode(w, r, &request)
	return func(p *contracts.AppTrafficPolicy) { p.Retries = &request }, ok
}

func balancingEdit(w http.ResponseWriter, r *http.Request) (policyEdit, bool) {
	request := contracts.PutLoadBalancingRequest{}
	ok := decode(w, r, &request)
	return func(p *contracts.AppTrafficPolicy) { p.LbAlgorithm = request.LbAlgorithm }, ok
}

func breakerEdit(w http.ResponseWriter, r *http.Request) (policyEdit, bool) {
	request := contracts.CircuitBreaker{}
	ok := decode(w, r, &request)
	return func(p *contracts.AppTrafficPolicy) { p.CircuitBreaker = &request }, ok
}

func (h *RoutingHandler) delivery(w http.ResponseWriter, r *http.Request) {
	settings, err := h.service.Delivery(r.Context(), scopeOf(r), r.PathValue(pathCluster))
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, settings, settings.Version)
}

func (h *RoutingHandler) saveDelivery(w http.ResponseWriter, r *http.Request) {
	current, err := h.service.Delivery(r.Context(), scopeOf(r), r.PathValue(pathCluster))
	if err != nil {
		fail(w, r, err)
		return
	}
	next := contracts.DeliverySettings{}
	if !middleware.RequireIfMatch(w, r, current.Version) || !decode(w, r, &next) {
		return
	}
	next.ClusterID, next.Version = current.ClusterID, current.Version
	saved, err := h.service.SaveDelivery(r.Context(), scopeOf(r), next)
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, saved, saved.Version)
}
