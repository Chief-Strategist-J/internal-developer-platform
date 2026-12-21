/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER DOMAIN EVENT EMISSION (V.3 role 06)

 1. Role:
    - Builds the AsyncAPI cluster event payloads (eventId, occurredAt, tenantId, actorId, clusterId, traceId, requestId, correlationId, entity refs) and stores them in the transactional outbox.
 2. Invariants:
    - Dry runs emit no event; payloads carry ids and entity metadata only, never secret values; arrays are never null.
    - Event types and keys come from contracts constants; zero inline comments below this header.
*/
package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *ClusterInfoService) WithEventPort(events interface {
	Emit(ctx context.Context, evt contracts.ClusterEvent) error
}) *ClusterInfoService {
	s.events = events
	return s
}

type eventSpec struct {
	Type      string
	Aggregate string
	AggID     string
	Action    string
	ClusterID string
	Extra     map[string]any
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (s *ClusterInfoService) buildClusterEvent(ctx context.Context, who CreateActor, spec eventSpec) contracts.ClusterEvent {
	id, at := uuid.NewString(), s.currentTime().UTC()
	payload := map[string]any{
		contracts.EventKeyEventID: id, contracts.EventKeyOccurredAt: at.Format(time.RFC3339Nano),
		contracts.EventKeyTenantID: who.TenantID, contracts.EventKeyActorID: who.ActorID, contracts.EventKeyClusterID: spec.ClusterID,
		contracts.EventKeyTraceID:       firstNonBlank(who.TraceID, instrument.TraceID(ctx)),
		contracts.EventKeyRequestID:     firstNonBlank(who.RequestID, id),
		contracts.EventKeyCorrelationID: firstNonBlank(who.CorrelationID, who.RequestID, id),
		contracts.EventKeyAction:        spec.Action,
	}
	if who.CausationID != "" {
		payload[contracts.EventKeyCausationID] = who.CausationID
	}
	for k, v := range spec.Extra {
		payload[k] = v
	}
	return contracts.ClusterEvent{ID: id, Type: spec.Type, AggregateType: spec.Aggregate, AggregateID: spec.AggID, TenantID: who.TenantID, OccurredAt: at, Payload: payload}
}

func (s *ClusterInfoService) emitClusterEvent(ctx context.Context, who CreateActor, spec eventSpec) {
	if who.DryRun || s.events == nil {
		return
	}
	evt := s.buildClusterEvent(ctx, who, spec)
	var err error
	for attempt := 1; attempt <= contracts.EventEmitMaxAttempts; attempt++ {
		if err = s.events.Emit(ctx, evt); err == nil {
			return
		}
		if attempt < contracts.EventEmitMaxAttempts {
			time.Sleep(time.Duration(attempt) * contracts.EventEmitBackoff)
		}
	}
	instrument.Log(ctx, observability.LogLevelError, contracts.LogEventEmitDropped,
		observability.String(contracts.AttrOperation, spec.Type), observability.String(contracts.AttrClusterID, spec.ClusterID),
		observability.String(contracts.EventKeyEventID, evt.ID))
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func namespaceCreatedExtra(req contracts.CreateNamespaceRequest) map[string]any {
	extra := map[string]any{"name": req.Name, "quotaPreset": req.QuotaPreset}
	if req.Labels != nil {
		extra["labels"] = req.Labels
	}
	return extra
}

func (s *ClusterInfoService) emitDrainEvent(ctx context.Context, who CreateActor, clusterID string, req contracts.DrainNodeRequest, out contracts.DrainNodeResult) {
	if req.DryRun || out.DryRun {
		return
	}
	s.emitClusterEvent(ctx, who, eventSpec{
		Type: contracts.EventTypeNodeDrained, Aggregate: contracts.EventAggNode, AggID: clusterID + "/" + out.NodeName,
		Action: contracts.AuditActionDrainNode, ClusterID: clusterID,
		Extra: map[string]any{"nodeName": out.NodeName, "cordoned": out.Cordoned, "evictedPods": nonNilStrings(out.EvictedPods), "skippedPods": nonNilStrings(out.SkippedPods)},
	})
}
