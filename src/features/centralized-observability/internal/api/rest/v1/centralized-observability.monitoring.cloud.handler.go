/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD MONITORING HANDLER (V.3 role 02)

 1. Role:
    - GET /api/v1/monitoring/cloud/{connectionId}/{kind}.
 2. Invariants:
    - The connection is resolved for the verified tenant only. Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

func (h *MonitoringHandler) Cloud(w http.ResponseWriter, r *http.Request) {
	window, ok := h.window(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	query := contracts.CloudQuery{
		Kind: r.PathValue("kind"), Region: q.Get("region"), Namespace: q.Get("namespace"), Metric: q.Get("metric"),
		Dimensions: q["dimension"], Filter: q.Get("filter"), LogGroup: q.Get("logGroup"), TargetGroup: q.Get("targetGroupArn"),
		PageToken: q.Get("pageToken"), Window: window,
	}
	monitoringReply(w, r, http.StatusOK, func(ctx context.Context, tenantID string) (contracts.CloudResult, error) {
		return h.svc.Cloud(ctx, tenantID, r.PathValue("connectionId"), query)
	})
}
