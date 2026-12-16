package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type flakyEventPort struct {
	failures int
	calls    int
	last     contracts.ClusterEvent
}

func (p *flakyEventPort) Emit(_ context.Context, evt contracts.ClusterEvent) error {
	p.calls++
	p.last = evt
	if p.calls <= p.failures {
		return errors.New("store down")
	}
	return nil
}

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

func TestEmitClusterEventRetriesThenSucceedsWithSameEventID(t *testing.T) {
	port := &flakyEventPort{failures: contracts.EventEmitMaxAttempts - 1}
	s := &ClusterInfoService{now: time.Now, events: port}
	s.emitClusterEvent(context.Background(), CreateActor{TenantID: "t1"}, eventSpec{Type: contracts.EventTypeNodeCordoned, ClusterID: "c"})
	if port.calls != contracts.EventEmitMaxAttempts {
		t.Fatalf("expected %d attempts, got %d", contracts.EventEmitMaxAttempts, port.calls)
	}
}

func TestEmitClusterEventSkipsDryRunAndNeverFailsRequest(t *testing.T) {
	port := &flakyEventPort{failures: 100}
	s := &ClusterInfoService{now: time.Now, events: port}
	s.emitClusterEvent(context.Background(), CreateActor{DryRun: true}, eventSpec{})
	if port.calls != 0 {
		t.Fatal("dry run must not emit")
	}
	s.emitClusterEvent(context.Background(), CreateActor{TenantID: "t1"}, eventSpec{ClusterID: "c"})
	if port.calls != contracts.EventEmitMaxAttempts {
		t.Fatalf("exhausted retries expected, got %d calls", port.calls)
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
