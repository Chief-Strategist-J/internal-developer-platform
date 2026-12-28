/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT CONTRACT VALUES

  - Names shared by the app rollout routes, their rules and the subset traffic adapter.
*/
package contracts

import "context"

const (
	SubsetStable        = "stable"
	SubsetCanary        = "canary"
	RolloutResourceType = "ROLLOUT"
	RolloutOpKind       = "APP_ROLLOUT_CREATE"
	OpStatusAccepted    = "ACCEPTED"
	ActorSystem         = "system"
	MaxReasonLength     = 512
	TotalWeight         = 100
	RuleIDDestinations  = "ROLLOUT_DESTINATIONS"
	RuleIDNamespace     = "ROLLOUT_NAMESPACE"
)

type MeshGuard struct {
	TenantLabelKey string
	ClusterDomain  string
	Protected      []string
}

type actorKey struct{}

func WithActor(ctx context.Context, actorID string) context.Context {
	return context.WithValue(ctx, actorKey{}, actorID)
}

func ActorFrom(ctx context.Context) string {
	if id, ok := ctx.Value(actorKey{}).(string); ok && id != "" {
		return id
	}
	return ActorSystem
}

func (e RolloutExecution) Scope() string {
	return firstNonEmpty(e.Namespace, e.TenantID)
}

func (i StartRolloutInput) Scope() string {
	return firstNonEmpty(i.Namespace, i.TenantID)
}

func firstNonEmpty(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

type AcceptedOperation struct {
	ID        string      `json:"id"`
	Kind      string      `json:"kind"`
	Status    string      `json:"status"`
	Resource  ResourceRef `json:"resource"`
	StatusURL string      `json:"statusUrl"`
	CreatedAt string      `json:"createdAt"`
}

type ResourceRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Href string `json:"href"`
}
