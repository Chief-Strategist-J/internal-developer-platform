/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG ROUTE (V.3 role 09)

 1. Role:
    - Serves the log copy; logs can hold secrets and personal data, so reading needs the infrastructure write permission.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func (rt *Router) registerLogs(mux *http.ServeMux) {
	rt.handleAs(mux, authz.ActionWrite, contracts.PathServerLogSummary, map[string]http.HandlerFunc{
		http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
			reply(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.LogSummary, error) {
				return rt.svc.LogSummary(ctx, a.TenantID, id)
			})(w, middleware.WithNextOperations(r, []string{"serverDeployment_listServerLogs"}))
		},
	})
	rt.handleAs(mux, authz.ActionWrite, contracts.PathServerLogs, map[string]http.HandlerFunc{
		http.MethodGet: func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			replyQuery(http.StatusOK, func(ctx context.Context, a contracts.Actor, id string) (contracts.LogPage, error) {
				return rt.svc.Logs(ctx, a.TenantID, id, q.Get("source"), q.Get("q"), q.Get("cursor"))
			})(w, r)
		},
	})
}
