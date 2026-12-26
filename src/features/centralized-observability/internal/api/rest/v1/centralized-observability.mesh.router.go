/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH ROUTES (V.3 role 01)

 - Fourteen read routes under /clusters/{clusterId}/mesh, behind the same guard as the other observability routes.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
)

func (r *ObservabilityRouter) meshHandlers() map[string]http.HandlerFunc {
	h := r.mesh
	service := h.Series(contracts.SignalService)
	return map[string]http.HandlerFunc{
		constants.EndpointNetMeshObsOverview:        h.Series(contracts.SignalOverview),
		constants.EndpointNetMeshObsTopology:        h.Topology(),
		constants.EndpointNetMeshObsTraffic:         h.Series(contracts.SignalTraffic),
		constants.EndpointNetMeshObsLatency:         h.Series(contracts.SignalLatency),
		constants.EndpointNetMeshObsErrors:          h.Series(contracts.SignalErrors),
		constants.EndpointNetMeshObsThroughput:      h.Series(contracts.SignalThroughput),
		constants.EndpointNetMeshObsConnections:     h.Series(contracts.SignalConnections),
		constants.EndpointNetMeshObsTraces:          h.Traces(),
		constants.EndpointNetMeshObsTraceByID:       h.Trace(),
		constants.EndpointNetMeshObsServiceMetrics:  service,
		constants.EndpointNetMeshObsServiceVersions: h.Versions(),
		constants.EndpointNetMeshServiceMetrics:     service,
		constants.EndpointNetMeshServiceTraces:      h.Traces(),
		constants.EndpointNetMeshServiceLogs:        h.Logs(),
	}
}

func (r *ObservabilityRouter) meshRoutes() []kernel.Route {
	out := []kernel.Route{}
	for pattern, handler := range r.meshHandlers() {
		out = append(out, kernel.Route{Method: http.MethodGet, Pattern: pattern, Handler: r.guard(instrument.TracedHandler(spanPrefix+"mesh.handler", handler))})
	}
	return out
}
