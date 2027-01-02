/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT ROUTER (V.3 role 01)

 1. Role:
    - Mounts every endpoint of the feature; each effectful route has its validation twin where offered.
*/
package restv1

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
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

func (rt *Router) handle(mux *http.ServeMux, path string, methods map[string]http.HandlerFunc) {
	rt.handleAs(mux, authz.ActionWrite, path, methods)
}

// handleAs mounts a path whose changes need the given permission.
func (rt *Router) handleAs(mux *http.ServeMux, change authz.Action, path string, methods map[string]http.HandlerFunc) {
	allowed := make([]string, 0, len(methods))
	wrapped := make(map[string]http.HandlerFunc, len(methods))
	for method, fn := range methods {
		action := change
		if method == http.MethodGet && !strings.HasPrefix(path, contracts.PathServerLogs) {
			action = authz.ActionRead
		}
		h := instrument.TracedHandler(contracts.FeatureName+".api "+method+" "+path, fn)
		if (method == http.MethodPost || method == http.MethodPatch) && rt.idemp != nil {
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
	rt.registerDiscovery(mux)
	rt.registerHistory(mux)
	rt.registerMonitoring(mux)
	rt.registerLogs(mux)
	rt.handle(mux, contracts.PathSettings, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, _ string) (contracts.SettingsView, error) {
			return s.Settings(ctx, a.TenantID)
		}),
		http.MethodPut: body(http.StatusOK, s.SaveSettings),
	})
	rt.handle(mux, contracts.PathServers, map[string]http.HandlerFunc{
		http.MethodGet: pagedList(func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Server, error) {
			return s.Servers(ctx, a.TenantID, after, limit)
		}, func(v contracts.Server) string { return v.ID }),
		http.MethodPost: body(http.StatusCreated, func(ctx context.Context, a contracts.Actor, _ string, req contracts.RegisterServerRequest) (contracts.Server, error) {
			return s.RegisterServer(ctx, a, req)
		}),
	})
	rt.handle(mux, contracts.PathServerByID, map[string]http.HandlerFunc{
		http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Server, error) {
			return s.Server(ctx, a.TenantID, id)
		}),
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
		http.MethodGet: pagedList(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.SetupRun, error) {
			return s.SetupRuns(ctx, a.TenantID, id, after, limit)
		}, func(v contracts.SetupRun) string { return v.ID }),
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
		http.MethodGet: pagedList(func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.App, error) {
			return s.Apps(ctx, a.TenantID, after, limit)
		}, func(v contracts.App) string { return v.ID }),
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
		http.MethodGet: pagedList(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.Release, error) {
			return s.Releases(ctx, a.TenantID, id, after, limit)
		}, func(v contracts.Release) string { return v.ID }),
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

func (rt *Router) registerDiscovery(mux *http.ServeMux) {
	s := rt.svc
	rt.handle(mux, contracts.PathDiscovery, map[string]http.HandlerFunc{http.MethodGet: rt.listDiscoveries, http.MethodPost: rt.startDiscovery})
	rt.twin(mux, contracts.PathDiscoveryCheck, rt.validateDiscovery)
	rt.handle(mux, contracts.PathDiscoveryJob, map[string]http.HandlerFunc{http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		job, err := s.Discovery(r.Context(), a.TenantID, r.PathValue(contracts.PathID), r.PathValue(contracts.PathJobID))
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		middleware.WriteSuccessEnvelope(w, withNext(r, job.Status), http.StatusOK, job)
	}})
	rt.handle(mux, contracts.PathDiscoveryRetry, map[string]http.HandlerFunc{http.MethodPost: func(w http.ResponseWriter, r *http.Request) {
		reply(http.StatusAccepted, func(ctx context.Context, a contracts.Actor, id string) (contracts.DiscoveryJob, error) {
			job, err := s.RetryDiscovery(ctx, a, id, r.PathValue(contracts.PathJobID))
			if err == nil {
				w.Header().Set(constants.HeaderLocation, strings.Replace(contracts.PathDiscovery, "{"+contracts.PathID+"}", id, 1)+"/"+job.ID)
			}
			return job, err
		})(w, r)
	}})
	for path, states := range map[string][]string{
		contracts.PathDiscoveryRetry:  {contracts.DiscoveryFailed, contracts.DiscoveryCancelled},
		contracts.PathDiscoveryCancel: {contracts.DiscoveryRunning},
	} {
		rt.twin(mux, path+":validate", func(w http.ResponseWriter, r *http.Request) {
			reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (map[string]bool, error) {
				job, err := s.Discovery(ctx, a.TenantID, id, r.PathValue(contracts.PathJobID))
				if err == nil && !slices.Contains(states, job.Status) {
					err = sharedErrors.NewConflictError("the discovery is " + job.Status)
				}
				return map[string]bool{"valid": err == nil}, err
			})(w, r)
		})
	}
	rt.handle(mux, contracts.PathDiscoveryCancel, map[string]http.HandlerFunc{http.MethodPost: func(w http.ResponseWriter, r *http.Request) {
		reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.DiscoveryJob, error) {
			return s.CancelDiscovery(ctx, a, id, r.PathValue(contracts.PathJobID))
		})(w, r)
	}})
	for path, keep := range map[string]func(contracts.DiscoverySection) bool{
		contracts.PathCapabilities: rules.Capability, contracts.PathPermissions: rules.Permission, contracts.PathWarnings: rules.Warning,
	} {
		rt.handle(mux, path, map[string]http.HandlerFunc{http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
			reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) ([]contracts.SectionSummary, error) {
				return s.DiscoveryReport(ctx, a.TenantID, id, r.PathValue(contracts.PathJobID), keep)
			})(w, r)
		}})
	}
	rt.handle(mux, contracts.PathRuntimes, map[string]http.HandlerFunc{http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) ([]contracts.SectionSummary, error) {
		return s.Runtimes(ctx, a.TenantID, id)
	})})
	rt.handle(mux, contracts.PathInventory, map[string]http.HandlerFunc{http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Inventory, error) {
		return s.Inventory(ctx, a.TenantID, id)
	})})
	rt.handle(mux, contracts.PathInventorySection, map[string]http.HandlerFunc{http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
		reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.DiscoverySection, error) {
			return s.InventorySection(ctx, a.TenantID, id, r.PathValue(contracts.PathSection))
		})(w, r)
	}})
}

func (rt *Router) registerHistory(mux *http.ServeMux) {
	s := rt.svc
	rt.handle(mux, contracts.PathActivity, map[string]http.HandlerFunc{http.MethodGet: paged(
		func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.Activity, error) {
			return s.Activity(ctx, a.TenantID, id, after, limit)
		}, func(a contracts.Activity) string { return a.ID })})
	rt.handle(mux, contracts.PathJobs, map[string]http.HandlerFunc{http.MethodGet: paged(
		func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Job, error) {
			return s.Jobs(ctx, a.TenantID, after, limit)
		}, func(j contracts.Job) string { return j.ID })})
	rt.handle(mux, contracts.PathJob, map[string]http.HandlerFunc{http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Job, error) {
		return s.Job(ctx, a.TenantID, id)
	})})
	rt.handle(mux, contracts.PathJobLogs, map[string]http.HandlerFunc{http.MethodGet: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.RuntimeLog, error) {
		return s.JobLog(ctx, a.TenantID, id)
	})})
	rt.handle(mux, contracts.PathRotate, map[string]http.HandlerFunc{http.MethodPost: body(http.StatusOK, s.RotateKey)})
	rt.twin(mux, contracts.PathRotateCheck, body(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string, req contracts.RotateKeyRequest) (map[string]bool, error) {
		_, err := s.ValidateRotation(ctx, a.TenantID, id, req)
		return map[string]bool{"valid": err == nil}, err
	}))
}

// twin serves a validation: it changes nothing, so it takes no Idempotency-Key.
func (rt *Router) twin(mux *http.ServeMux, path string, fn http.HandlerFunc) {
	rt.twinAs(mux, authz.ActionWrite, path, fn)
}

func (rt *Router) twinAs(mux *http.ServeMux, change authz.Action, path string, fn http.HandlerFunc) {
	if rt.rbac != nil {
		fn = rt.rbac.RequirePermission(authz.ResourceInfrastructure, change, fn)
	}
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			middleware.WriteMethodNotAllowed(w, r, http.MethodPost)
			return
		}
		fn(w, r)
	})
}

// action serves a body and its validation twin from one function; dry changes nothing.
func action[Req, T any](rt *Router, mux *http.ServeMux, path string, optional bool, write func(http.ResponseWriter, *http.Request, T), fn func(context.Context, contracts.Actor, string, Req, bool) (T, error)) {
	serve := func(dry bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req Req
			a, ok := actor(w, r)
			if !ok || !decode(w, r, &req, optional) {
				return
			}
			out, err := fn(r.Context(), a, r.PathValue(contracts.PathID), req, dry)
			switch {
			case err != nil:
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			case dry:
				valid(w, r)
			default:
				write(w, r, out)
			}
		}
	}
	rt.handle(mux, path, map[string]http.HandlerFunc{http.MethodPost: serve(false)})
	rt.twin(mux, path+":validate", serve(true))
}

func (rt *Router) registerPlans(mux *http.ServeMux) {
	s := rt.svc
	action(rt, mux, contracts.PathPlanGenerate, false, draft, func(ctx context.Context, a contracts.Actor, _ string, req contracts.GeneratePlanRequest, dry bool) (contracts.Plan, error) {
		return s.GeneratePlan(ctx, a, req, dry)
	})
	rt.handle(mux, contracts.PathPlans, map[string]http.HandlerFunc{http.MethodGet: paged(
		func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Plan, error) {
			return s.Plans(ctx, a.TenantID, after, limit)
		}, func(p contracts.Plan) string { return p.ID })})
	get := func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		plan, err := s.Plan(r.Context(), a.TenantID, r.PathValue(contracts.PathID))
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return
		}
		writePlan(w, r, http.StatusOK, plan)
	}
	rt.handle(mux, contracts.PathPlan, map[string]http.HandlerFunc{http.MethodGet: get, http.MethodPatch: func(w http.ResponseWriter, r *http.Request) {
		var req contracts.ModifyPlanRequest
		if !decode(w, r, &req, false) {
			return
		}
		rt.onPlan(http.StatusOK, false, func(ctx context.Context, a contracts.Actor, p contracts.Plan) (contracts.Plan, error) {
			return s.ModifyPlan(ctx, a, p, req)
		})(w, r)
	}})
	rt.handle(mux, contracts.PathPlan+"/execution", map[string]http.HandlerFunc{http.MethodGet: get})
	rt.twin(mux, contracts.PathPlan+"/validate", rt.onPlan(http.StatusOK, true, func(ctx context.Context, a contracts.Actor, p contracts.Plan) (contracts.Plan, error) {
		return p, s.ValidatePlan(ctx, a, p)
	}))
	for name, t := range map[string]struct {
		status int
		fn     func(context.Context, contracts.Actor, contracts.Plan, bool) (contracts.Plan, error)
	}{
		"approve": {http.StatusOK, s.ApprovePlan}, "reject": {http.StatusOK, s.RejectPlan},
		"execute": {http.StatusAccepted, s.ExecutePlan}, "rollback": {http.StatusAccepted, s.RollbackPlan},
	} {
		run := func(dry bool) http.HandlerFunc {
			return rt.onPlan(t.status, dry, func(ctx context.Context, a contracts.Actor, p contracts.Plan) (contracts.Plan, error) {
				return t.fn(ctx, a, p, dry)
			})
		}
		change := authz.ActionExecute
		if name == "reject" {
			change = authz.ActionWrite
		}
		rt.handleAs(mux, change, contracts.PathPlan+"/"+name, map[string]http.HandlerFunc{http.MethodPost: run(false)})
		rt.twinAs(mux, change, contracts.PathPlan+"/"+name+":validate", run(true))
	}
}

func (rt *Router) registerIntegrations(mux *http.ServeMux) {
	s := rt.svc
	rt.handle(mux, contracts.PathIntegrations, map[string]http.HandlerFunc{http.MethodGet: paged(
		func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Integration, error) {
			return s.Integrations(ctx, a.TenantID, after, limit)
		}, func(i contracts.Integration) string { return i.Name })})
	// current returns the stored version, zero when there is none.
	current := func(w http.ResponseWriter, r *http.Request) (contracts.Actor, int64, bool) {
		a, ok := actor(w, r)
		if !ok {
			return a, 0, false
		}
		in, err := s.Integration(r.Context(), a.TenantID, r.PathValue(contracts.PathName))
		if app, known := sharedErrors.AsApplicationError(err); known && app.StatusCode == http.StatusNotFound {
			return a, 0, true
		}
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return a, 0, false
		}
		return a, in.Version, true
	}
	rt.handle(mux, contracts.PathIntegration, map[string]http.HandlerFunc{
		http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
			a, ok := actor(w, r)
			if !ok {
				return
			}
			in, err := s.Integration(r.Context(), a.TenantID, r.PathValue(contracts.PathName))
			if err != nil {
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
				return
			}
			etag(w, in.Version)
			ok200(w, r, in)
		},
		http.MethodPut: func(w http.ResponseWriter, r *http.Request) {
			var req contracts.SaveIntegrationRequest
			if !decode(w, r, &req, false) {
				return
			}
			a, version, ok := current(w, r)
			if !ok || (version != 0 && !middleware.RequireIfMatch(w, r, version)) {
				return
			}
			in, err := s.SaveIntegration(r.Context(), a, r.PathValue(contracts.PathName), version, req)
			if err != nil {
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
				return
			}
			etag(w, in.Version)
			ok200(w, r, in)
		},
		http.MethodDelete: func(w http.ResponseWriter, r *http.Request) {
			a, version, ok := current(w, r)
			if !ok {
				return
			}
			if version == 0 {
				middleware.WriteDomainError(w, r, sharedErrors.NewNotFoundError("integration not found"), http.StatusNotFound)
				return
			}
			if !middleware.RequireIfMatch(w, r, version) {
				return
			}
			name := r.PathValue(contracts.PathName)
			if err := s.DeleteIntegration(r.Context(), a, name, version); err != nil {
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
				return
			}
			ok200(w, r, map[string]string{"id": name})
		},
	})
}

func (rt *Router) registerMonitoring(mux *http.ServeMux) {
	rt.registerIntegrations(mux)
	rt.registerPlans(mux)
	rt.registerApplications(mux)
	rt.registerConnections(mux)
	rt.registerAudit(mux)
	for _, kind := range []string{contracts.KindAgent, contracts.KindCollector} {
		rt.registerComponents(mux, kind)
	}
}

func get(h http.HandlerFunc) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{http.MethodGet: h}
}

func (rt *Router) registerComponents(mux *http.ServeMux, kind string) {
	s := rt.svc
	base := contracts.PathAPI + "/" + kind + "s"
	one := base + "/{id}"
	component := func(ctx context.Context, a contracts.Actor, kind, id string) (contracts.Component, error) {
		return s.Component(ctx, a.TenantID, kind, id)
	}
	methods := get(paged(func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Component, error) {
		return s.Components(ctx, a.TenantID, kind, after, limit)
	}, func(c contracts.Component) string { return c.ID }))
	config := view(kind, func(ctx context.Context, a contracts.Actor, kind, id string) (contracts.Spec, error) {
		c, err := s.Component(ctx, a.TenantID, kind, id)
		return c.Spec, err
	})
	change := func(path, verb string) {
		action(rt, mux, one+path, verb != contracts.ActionReplace, draft,
			func(ctx context.Context, a contracts.Actor, id string, req contracts.ChangeComponentRequest, dry bool) (contracts.Plan, error) {
				return s.ChangeComponent(ctx, a, kind, id, verb, req, dry)
			})
	}
	rt.handle(mux, one, get(view(kind, component)))
	change("/restart", contracts.ActionRestart)
	if kind == contracts.KindAgent {
		change("/upgrade", contracts.ActionReplace)
		change("/uninstall", contracts.ActionRemove)
		rt.handle(mux, one+"/health", get(view(kind, s.ComponentState)))
		rt.handle(mux, one+"/version", get(view(kind, component)))
		serve := func(dry bool) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				var req contracts.ChangeComponentRequest
				a, ok := actor(w, r)
				if !ok || !decode(w, r, &req, false) {
					return
				}
				plan, err := s.ChangeComponent(r.Context(), a, kind, r.PathValue(contracts.PathID), contracts.ActionReplace, req, dry)
				switch {
				case err != nil:
					middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
				case dry:
					valid(w, r)
				default:
					draft(w, r, plan)
				}
			}
		}
		rt.handle(mux, one+"/config", map[string]http.HandlerFunc{http.MethodGet: config, http.MethodPost: serve(false)})
		rt.twin(mux, one+"/config:validate", serve(true))
		action(rt, mux, one+"/revoke", true, ok200[contracts.Component],
			func(ctx context.Context, a contracts.Actor, id string, _ struct{}, dry bool) (contracts.Component, error) {
				return s.RevokeAgent(ctx, a, id, dry)
			})
		action(rt, mux, contracts.PathEnrollment, false, created201[contracts.Enrollment],
			func(ctx context.Context, a contracts.Actor, _ string, req contracts.EnrollmentRequest, dry bool) (contracts.Enrollment, error) {
				return s.IssueEnrollment(ctx, a, req, dry)
			})
		action(rt, mux, contracts.PathAgentRegister, false, created201[contracts.Component],
			func(ctx context.Context, a contracts.Actor, _ string, req contracts.EnrollRequest, dry bool) (contracts.Component, error) {
				return s.Enroll(ctx, a, req, dry)
			})
	} else {
		change("/configure", contracts.ActionReplace)
		register := func(dry bool) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				var req contracts.RegisterComponentRequest
				a, ok := actor(w, r)
				if !ok || !decode(w, r, &req, false) {
					return
				}
				plan, err := s.RegisterComponent(r.Context(), a, kind, req, dry)
				switch {
				case err != nil:
					middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
				case dry:
					valid(w, r)
				default:
					draft(w, r, plan)
				}
			}
		}
		methods[http.MethodPost] = register(false)
		rt.twin(mux, base+":validate", register(true))
		rt.handle(mux, one+"/status", get(view(kind, s.ComponentState)))
		rt.handle(mux, one+"/config", get(config))
		rt.handle(mux, one+"/targets", get(view(kind, component)))
		rt.handle(mux, one+"/errors", get(view(kind, s.ComponentErrors)))
		rt.twin(mux, one+"/validate", view(kind, s.ComponentState))
	}
	rt.handle(mux, base, methods)
	rt.handle(mux, one+"/audit", get(paged(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.RemoteCommand, error) {
		c, err := s.Component(ctx, a.TenantID, kind, id)
		if err != nil {
			return nil, err
		}
		return s.Commands(ctx, a.TenantID, c.ServerID, c.Name, after, limit)
	}, func(c contracts.RemoteCommand) string { return c.ID })))
}

func (rt *Router) registerConnections(mux *http.ServeMux) {
	s := rt.svc
	connection := reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Connection, error) {
		return s.Connection(ctx, a.TenantID, id)
	})
	disconnect := func(path, method string) {
		serve := func(dry bool) http.HandlerFunc {
			return reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Connection, error) {
				return s.Disconnect(ctx, a, id, dry)
			})
		}
		if method == http.MethodPost {
			rt.handle(mux, path, map[string]http.HandlerFunc{method: serve(false)})
		}
		rt.twin(mux, path+":validate", serve(true))
	}
	disconnect(contracts.PathDisconnect, http.MethodPost)
	rt.handle(mux, contracts.PathConnection, map[string]http.HandlerFunc{http.MethodGet: connection,
		http.MethodDelete: reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.Connection, error) {
			return s.Disconnect(ctx, a, id, false)
		})})
	rt.handle(mux, contracts.PathConnection+"/health", get(reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.TestResult, error) {
		return s.Status(ctx, a.TenantID, id)
	})))
	rt.handle(mux, contracts.PathConnection+"/permissions", get(reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) ([]contracts.SectionSummary, error) {
		return s.Permissions(ctx, a.TenantID, id)
	})))
	rt.handle(mux, contracts.PathConnection+"/reconnect", map[string]http.HandlerFunc{http.MethodPost: reply(http.StatusOK, s.TestServer)})
	rt.handle(mux, contracts.PathConnections+"/ssh/test", map[string]http.HandlerFunc{http.MethodPost: body(http.StatusOK,
		func(ctx context.Context, a contracts.Actor, _ string, req contracts.ConnectionRequest) (contracts.TestResult, error) {
			return s.TestServer(ctx, a, req.ServerID)
		})})
	rt.handle(mux, contracts.PathConnections+"/ssh/validate-host-key", map[string]http.HandlerFunc{http.MethodPost: body(http.StatusOK,
		func(ctx context.Context, a contracts.Actor, _ string, req contracts.HostKeyRequest) (contracts.TestResult, error) {
			return s.TrustServer(ctx, a, req.ServerID, contracts.TrustServerRequest{Fingerprint: req.Fingerprint})
		})})
	action(rt, mux, contracts.PathAdopt, false, created201[contracts.Component],
		func(ctx context.Context, a contracts.Actor, _ string, req contracts.AdoptRequest, dry bool) (contracts.Component, error) {
			return s.Adopt(ctx, a, req, dry)
		})
}

func (rt *Router) registerApplications(mux *http.ServeMux) {
	s := rt.svc
	rt.handle(mux, contracts.PathApplications, get(paged(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.Application, error) {
		apps, err := s.Applications(ctx, a.TenantID, id)
		if err != nil {
			return nil, err
		}
		start := slices.IndexFunc(apps, func(app contracts.Application) bool { return app.ID > after })
		if start < 0 {
			return []contracts.Application{}, nil
		}
		return apps[start:min(len(apps), start+limit)], nil
	}, func(a contracts.Application) string { return a.ID })))
	for suffix, pick := range map[string]func(contracts.Application) any{
		"":             func(a contracts.Application) any { return a },
		"/processes":   func(a contracts.Application) any { return a.Processes },
		"/ports":       func(a contracts.Application) any { return map[string]string{"ports": a.Ports} },
		"/log-sources": func(a contracts.Application) any { return a.LogSources },
		"/technology":  func(a contracts.Application) any { return map[string]string{"technology": a.Technology} },
	} {
		rt.handle(mux, contracts.PathApplication+suffix, get(func(w http.ResponseWriter, r *http.Request) {
			reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (any, error) {
				app, err := s.Application(ctx, a.TenantID, id, r.PathValue(contracts.PathAppID))
				if err != nil {
					return nil, err
				}
				return pick(app), nil
			})(w, r)
		}))
	}
	rt.handle(mux, contracts.PathApplication+"/dependencies", get(func(w http.ResponseWriter, r *http.Request) {
		reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) ([]string, error) {
			return s.Dependencies(ctx, a.TenantID, id, r.PathValue(contracts.PathAppID))
		})(w, r)
	}))
	list := func(w http.ResponseWriter, r *http.Request) {
		paged(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.HealthCheck, error) {
			return s.Checks(ctx, a.TenantID, id, r.PathValue(contracts.PathAppID), after, limit)
		}, func(c contracts.HealthCheck) string { return c.ID })(w, r)
	}
	save := func(dry bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req contracts.SaveCheckRequest
			a, ok := actor(w, r)
			if !ok || !decode(w, r, &req, false) {
				return
			}
			out, err := s.SaveCheck(r.Context(), a, r.PathValue(contracts.PathID), r.PathValue(contracts.PathAppID), req, dry)
			switch {
			case err != nil:
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			case dry:
				ok200(w, r, map[string]bool{"valid": true})
			default:
				w.Header().Set(constants.HeaderLocation, r.URL.Path)
				created201(w, r, out)
			}
		}
	}
	rt.handle(mux, contracts.PathHealthChecks, map[string]http.HandlerFunc{http.MethodGet: list, http.MethodPost: save(false)})
	rt.twin(mux, contracts.PathHealthChecks+":validate", save(true))
	rt.handle(mux, contracts.PathHealthCheck, map[string]http.HandlerFunc{http.MethodDelete: func(w http.ResponseWriter, r *http.Request) {
		reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, serverID string) (map[string]string, error) {
			id := r.PathValue(contracts.PathCheckID)
			return map[string]string{"id": id}, s.DeleteCheck(ctx, a, serverID, r.PathValue(contracts.PathAppID), id)
		})(w, r)
	}})
}

func (rt *Router) registerAudit(mux *http.ServeMux) {
	s := rt.svc
	activity := func(a contracts.Activity) string { return a.ID }
	rt.handle(mux, contracts.PathRemoteCommands, get(paged(func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.RemoteCommand, error) {
		return s.Commands(ctx, a.TenantID, "", "", after, limit)
	}, func(c contracts.RemoteCommand) string { return c.ID })))
	rt.handle(mux, contracts.PathChanges, get(paged(func(ctx context.Context, a contracts.Actor, _, after string, limit int) ([]contracts.Activity, error) {
		return s.Events(ctx, a.TenantID, contracts.AggregatePlan, "", after, limit)
	}, activity)))
	rt.handle(mux, contracts.PathDiscoveryAudit, get(func(w http.ResponseWriter, r *http.Request) {
		paged(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.Activity, error) {
			job, err := s.Discovery(ctx, a.TenantID, id, r.PathValue(contracts.PathJobID))
			if err != nil {
				return nil, err
			}
			return s.Events(ctx, a.TenantID, "", job.ID, after, limit)
		}, activity)(w, r)
	}))
	rt.handle(mux, contracts.PathJobEvents, get(paged(func(ctx context.Context, a contracts.Actor, id, after string, limit int) ([]contracts.Activity, error) {
		if _, err := s.Job(ctx, a.TenantID, id); err != nil {
			return nil, err
		}
		return s.Events(ctx, a.TenantID, "", id, after, limit)
	}, activity)))
	for path, fn := range map[string]func(context.Context, contracts.Actor, string, bool) (contracts.Job, error){
		contracts.PathJobCancel: s.CancelJob, contracts.PathJobRetry: s.RetryJob,
	} {
		action(rt, mux, path, true, ok200[contracts.Job], func(ctx context.Context, a contracts.Actor, id string, _ struct{}, dry bool) (contracts.Job, error) {
			return fn(ctx, a, id, dry)
		})
	}
}
