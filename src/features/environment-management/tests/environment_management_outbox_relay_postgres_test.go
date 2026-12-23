/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT OUTBOX RELAY POSTGRES TEST

 1. Role:
    - With no broker and an unconfigured control plane, the module's only relay must leave the row queued.
 2. Invariants:
    - Real PostgreSQL and the real control-plane adapter; zero fakes; CMT-0.
*/
package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
)

func TestOutboxRelayKeepsUndeliveredRowQueued(t *testing.T) {
	db := openAppEnvDB(t)
	mod, _, tenant := buildAppEnvTestModule(t, db)
	cleanupAppEnvTenants(t, db, tenant)
	repo := adapters.NewPostgresRegistryAdapter(db)
	ctx := infradb.WithPlatformScope(context.Background())
	id := appendOutboxRow(t, ctx, repo, tenant)
	relays := 0
	for _, lc := range mod.Lifecycles() {
		relay, ok := lc.(*messaging.OutboxRelay)
		if !ok {
			continue
		}
		relays++
		if err := relay.Relay(context.Background()); err == nil {
			t.Fatal("relay must fail when the alert cannot be delivered")
		}
	}
	if relays != 1 {
		t.Fatalf("want one outbox relay, got %d", relays)
	}
	got, err := repo.GetOutbox(ctx, tenant, id)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.PublishedAt != nil {
		t.Fatal("undelivered row was marked published")
	}
}

func appendOutboxRow(t *testing.T, ctx context.Context, repo *adapters.PostgresRegistryAdapter, tenant string) string {
	t.Helper()
	id := fmt.Sprintf("relay-%d", time.Now().UnixNano())
	row := contracts.OutboxEvent{
		ID: id, AggregateType: "environment", AggregateID: id, AggregateVersion: 1, EventType: "environment-management.relay.test.v1",
		SchemaVersion: "v1", Payload: "{}", Headers: map[string]string{"tenant_id": tenant}, OccurredAt: time.Unix(0, 0).UTC(),
	}
	if err := repo.AppendOutbox(ctx, row); err != nil {
		t.Fatalf("append: %v", err)
	}
	return id
}
