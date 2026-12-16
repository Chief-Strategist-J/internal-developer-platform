/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING EVENT CONTEXT (V.3 role 04)

 1. Role:
    - Carries the originating request identity (actor, trace, request and correlation ids) from the handler to the registry adapter so the cluster.registered event is stored with the registration.
 2. Invariants:
    - Pure typed values and context helpers; zero inline comments below this header.
*/
package contracts

import "context"

const (
	EventTypeClusterRegistered = "kubernetes-workload-provisioning.cluster.registered.v1"
	EventSourceClusters        = "self-service-provisioning"
	EventAggregateCluster      = "cluster"
	EventActionClusterRegister = "cluster.register"
	ProviderGKE                = "gke"
	ClusterNameSeparator       = "/"
)

type EventMeta struct {
	TenantID      string
	ActorID       string
	TraceID       string
	RequestID     string
	CorrelationID string
	CausationID   string
}

type eventMetaKey struct{}

func WithEventMeta(ctx context.Context, meta EventMeta) context.Context {
	return context.WithValue(ctx, eventMetaKey{}, meta)
}

func EventMetaFrom(ctx context.Context) EventMeta {
	meta, _ := ctx.Value(eventMetaKey{}).(EventMeta)
	return meta
}
