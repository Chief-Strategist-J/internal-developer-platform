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
	"net/http"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type Router struct {
	svc   *service.Service
	rbac  *middleware.RBACMiddleware
	idemp *middleware.IdempotencyMiddleware
}

func NewRouter(svc *service.Service, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *Router {
	return &Router{svc: svc, rbac: rbac, idemp: idemp}
}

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

func (rt *Router) handle(mux *http.ServeMux, path string, methods map[string]http.HandlerFunc) {
	allowed := make([]string, 0, len(methods))
	wrapped := make(map[string]http.HandlerFunc, len(methods))
	for method, fn := range methods {
		action := authz.ActionWrite
		if method == http.MethodGet {
			action = authz.ActionRead
		}
		h := instrument.TracedHandler(contracts.FeatureName+".api "+method+" "+path, fn)
		if method == http.MethodPost && rt.idemp != nil {
			h = rt.idemp.WrapRequired(path, h)
		}
		if rt.rbac != nil {
			h = rt.rbac.RequirePermission(authz.ResourceInfrastructure, action, h)
		}
		wrapped[method] = h
		allowed = append(allowed, method)
	}
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		if fn, ok := wrapped[r.Method]; ok {
			fn(w, r)
			return
		}
		middleware.WriteMethodNotAllowed(w, r, allowed...)
	})
}

func (rt *Router) RegisterRoutes(mux *http.ServeMux) {
	s := rt.svc
	rt.handle(mux, contracts.PathSettings, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, _ string) (contracts.SettingsView, error) {
			return s.Settings(ctx, a.TenantID)
		}),
		http.MethodPut: body(http.StatusOK, s.SaveSettings),
	})
	rt.handle(mux, contracts.PathServers, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, _ string) (contracts.Page[contracts.Server], error) {
			return s.Servers(ctx, a.TenantID)
		}),
		http.MethodPost: body(http.StatusCreated, func(ctx context.Context, a contracts.Actor, _ string, req contracts.RegisterServerRequest) (contracts.Server, error) {
			return s.RegisterServer(ctx, a, req)
		}),
	})
	rt.handle(mux, contracts.PathServerByID, map[string]http.HandlerFunc{
		http.MethodDelete: remove(s.DeleteServer),
		http.MethodPatch:  body(http.StatusOK, s.UpdateServer),
	})
	rt.handle(mux, contracts.PathServerSetup, map[string]http.HandlerFunc{http.MethodPost: func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			body(http.StatusAccepted, s.Setup)(w, r)
			return
		}
		reply(http.StatusAccepted, func(ctx context.Context, a contracts.Actor, id string) (contracts.SetupRun, error) {
			return s.Setup(ctx, a, id, contracts.SetupRequest{})
		})(w, r)
	}})
	rt.handle(mux, contracts.PathSetupRuns, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Page[contracts.SetupRun], error) {
			return s.SetupRuns(ctx, a.TenantID, id)
		}),
	})
	rt.handle(mux, contracts.PathSetupRun, map[string]http.HandlerFunc{
		http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
			reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.SetupRun, error) {
				return s.SetupRun(ctx, a.TenantID, id, r.PathValue(contracts.PathRunID))
			})(w, r)
		},
	})
	rt.handle(mux, contracts.PathServerStat, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.TestResult, error) {
			return s.Status(ctx, a.TenantID, id)
		}),
	})
	rt.handle(mux, contracts.PathAppCert, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Certificate, error) {
			return s.Certificate(ctx, a.TenantID, id)
		}),
		http.MethodPost: reply(http.StatusOK, s.IssueCertificate),
	})
	rt.handle(mux, contracts.PathAppDNS, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.DNSState, error) {
			return s.DNS(ctx, a.TenantID, id)
		}),
		http.MethodPost: body(http.StatusOK, s.SaveDNS),
	})
	rt.handle(mux, contracts.PathServerTrust, map[string]http.HandlerFunc{http.MethodPost: body(http.StatusOK, s.TrustServer)})
	rt.handle(mux, contracts.PathServerTest, map[string]http.HandlerFunc{http.MethodPost: reply(http.StatusOK, s.TestServer)})
	rt.handle(mux, contracts.PathApps, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, _ string) (contracts.Page[contracts.App], error) {
			return s.Apps(ctx, a.TenantID)
		}),
		http.MethodPost: body(http.StatusAccepted, func(ctx context.Context, a contracts.Actor, _ string, req contracts.CreateAppRequest) (contracts.Release, error) {
			return s.CreateApp(ctx, a, req)
		}),
	})
	rt.handle(mux, contracts.PathAppByID, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.App, error) {
			return s.App(ctx, a.TenantID, id)
		}),
		http.MethodDelete: remove(s.DeleteApp),
	})
	rt.handle(mux, contracts.PathAppDeploy, map[string]http.HandlerFunc{http.MethodPost: body(http.StatusAccepted, s.Deploy)})
	rt.handle(mux, contracts.PathAppRollback, map[string]http.HandlerFunc{http.MethodPost: body(http.StatusAccepted, s.Rollback)})
	rt.handle(mux, contracts.PathAppReleases, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Page[contracts.Release], error) {
			return s.Releases(ctx, a.TenantID, id)
		}),
	})
	rt.handle(mux, contracts.PathAppLogs, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.RuntimeLog, error) {
			return s.RuntimeLog(ctx, a.TenantID, id)
		}),
	})
	rt.handle(mux, contracts.PathReleaseByID, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Release, error) {
			return s.Release(ctx, a.TenantID, id)
		}),
	})
}
