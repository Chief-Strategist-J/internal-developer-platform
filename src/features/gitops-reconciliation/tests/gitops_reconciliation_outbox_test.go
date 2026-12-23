package tests

import (
	"context"

	"testing"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
)

const outboxRelayLimit = 1000

func ownedOutboxEvents(t *testing.T, outbox *adapters.PostgresOutboxAdapter, tenant string) []contracts.OutboxEvent {
	t.Helper()
	all, err := outbox.FetchUnpublished(context.Background(), outboxRelayLimit)
	if err != nil {
		t.Fatalf("unexpected error fetching unpublished: %v", err)
	}
	owned := make([]contracts.OutboxEvent, 0)
	for _, ev := range all {
		if ev.TenantID == tenant {
			owned = append(owned, ev)
		}
	}
	return owned
}
