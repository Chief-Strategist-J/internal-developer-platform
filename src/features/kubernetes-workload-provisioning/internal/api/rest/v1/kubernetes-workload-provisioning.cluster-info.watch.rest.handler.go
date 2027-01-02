/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER WATCH HANDLER (V.3 role 02)

 1. Role:
    - Serves a pod or event list as server-sent events when watch=true.
 2. Invariants:
    - The stream ends at the request deadline; the client reconnects. An error before the first event is a problem response.
    - Zero inline comments below this header.
*/
package restv1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func wantsWatch(r *http.Request) bool {
	return r.URL.Query().Has(contracts.QueryWatch)
}

type watchStream struct {
	w       http.ResponseWriter
	r       *http.Request
	started bool
}

func (s *watchStream) open() error {
	if s.started {
		return nil
	}
	control := http.NewResponseController(s.w)
	if deadline, ok := s.r.Context().Deadline(); ok {
		if err := control.SetWriteDeadline(deadline); err != nil {
			return err
		}
	}
	s.w.Header().Set(constants.HeaderContentType, "text/event-stream")
	s.w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	s.w.WriteHeader(http.StatusOK)
	s.started = true
	return control.Flush()
}

func (s *watchStream) send(event contracts.WatchEvent) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if err := s.open(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event.Type, raw); err != nil {
		return err
	}
	return http.NewResponseController(s.w).Flush()
}

func matchesWatchFilter(r *http.Request, event contracts.WatchEvent) bool {
	q := r.URL.Query()
	if pod := event.Pod; pod != nil {
		node, phase := q.Get(contracts.QueryNode), q.Get(contracts.QueryPhase)
		return (node == "" || pod.Node == node) && (phase == "" || strings.EqualFold(pod.Phase, phase))
	}
	kind := q.Get(contracts.QueryType)
	return kind == "" || event.Event == nil || strings.EqualFold(event.Event.Type, kind)
}

func (h *ClusterInfoHandler) watch(w http.ResponseWriter, r *http.Request, resource string) {
	tenant, ok := clusterTenant(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get(contracts.QueryWatch) != contracts.QueryWatchOn {
		middleware.WriteApplicationProblem(w, r, sharedErrors.NewValidationError("watch accepts only true").AtQuery("watch"))
		return
	}
	stream := &watchStream{w: w, r: r}
	err := h.svc.Watch(r.Context(), service.ClusterWatch{
		Scope:    service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)},
		Resource: resource, Namespace: r.URL.Query().Get(contracts.QueryNamespace),
	}, func(event contracts.WatchEvent) error {
		if !matchesWatchFilter(r, event) {
			return nil
		}
		return stream.send(event)
	})
	if err != nil && !stream.started {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	if err == nil && !stream.started {
		_ = stream.open()
	}
}

func (h *ClusterInfoHandler) ClusterNetwork(w http.ResponseWriter, r *http.Request) {
	tenant, ok := clusterTenant(w, r)
	if !ok || !noQuery(w, r) {
		return
	}
	out, err := h.svc.ClusterNetwork(r.Context(), service.ClusterScope{TenantID: tenant, ClusterID: r.PathValue("clusterId"), Platform: isPlatformScope(r)})
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
		return
	}
	writeRead(w, r, out)
}
