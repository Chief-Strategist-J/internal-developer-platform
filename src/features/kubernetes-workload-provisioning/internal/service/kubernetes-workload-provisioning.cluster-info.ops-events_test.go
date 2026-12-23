package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

func TestBuildClusterEventCarriesContractKeys(t *testing.T) {
	s := &ClusterInfoService{now: time.Now}
	who := CreateActor{TenantID: "t1", ActorID: "u1", RequestID: "rq"}
	evt := s.buildClusterEvent(context.Background(), who, eventSpec{
		Type: contracts.EventTypeNodeCordoned, Aggregate: contracts.EventAggNode, AggID: "c/n1", Action: "a", ClusterID: "c", Extra: map[string]any{"node": "n1"},
	})
	for _, k := range []string{contracts.EventKeyEventID, contracts.EventKeyOccurredAt, contracts.EventKeyTenantID, contracts.EventKeyActorID,
		contracts.EventKeyClusterID, contracts.EventKeyTraceID, contracts.EventKeyRequestID, contracts.EventKeyCorrelationID, contracts.EventKeyAction, "node"} {
		if _, ok := evt.Payload[k]; !ok {
			t.Fatalf("payload is missing %s", k)
		}
	}
	if evt.Payload[contracts.EventKeyCorrelationID] != "rq" || evt.TenantID != "t1" {
		t.Fatalf("correlation must fall back to request id and tenant must propagate: %v", evt.Payload)
	}
}

func TestTraceOpPropagatesResultAndError(t *testing.T) {
	got, err := traceOp(context.Background(), "Op", func(context.Context) (int, error) { return 7, nil })
	if err != nil || got != 7 {
		t.Fatalf("unexpected %v %v", got, err)
	}
	want := errors.New("boom")
	if _, err = traceOp(context.Background(), "Op", func(context.Context) (int, error) { return 0, want }); !errors.Is(err, want) {
		t.Fatalf("error must pass through, got %v", err)
	}
	if resultLabel(nil) != contracts.ResultOK || resultLabel(want) != contracts.ResultError {
		t.Fatal("result labels mismatch")
	}
}
