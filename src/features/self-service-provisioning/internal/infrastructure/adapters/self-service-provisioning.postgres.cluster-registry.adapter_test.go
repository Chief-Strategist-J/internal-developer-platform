package adapters

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
)

func TestBuildClusterRegisteredPayloadCarriesContractKeys(t *testing.T) {
	rec := contracts.ClusterRecord{Version: 1, CreatedAt: time.Unix(0, 0), UpdatedAt: time.Unix(0, 0)}
	rec.Spec.ClusterID, rec.Spec.ProjectID = "c1", "p1"
	meta := contracts.EventMeta{TenantID: "t1", ActorID: "u1", TraceID: "tr", RequestID: "rq", CorrelationID: "co"}
	p := buildClusterRegisteredPayload(context.Background(), meta, "evt-1", time.Unix(0, 0), rec)
	for _, k := range []string{"eventId", "occurredAt", "tenantId", "actorId", "clusterId", "traceId", "requestId", "correlationId", "action", "cluster"} {
		if _, ok := p[k]; !ok {
			t.Fatalf("payload is missing %s", k)
		}
	}
	if p["tenantId"] != "t1" || p["action"] != contracts.EventActionClusterRegister {
		t.Fatalf("unexpected tenant or action: %v %v", p["tenantId"], p["action"])
	}
	cluster := p["cluster"].(map[string]any)
	if _, ok := cluster["labels"].(map[string]string); !ok {
		t.Fatal("labels must be a non-nil map")
	}
}
