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

	environmentmanagement "internal-developer-platform/src/features/environment-management"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
)

const unreachableCIRunnerURL = "http://127.0.0.1:0"

func TestOutboxRelayKeepsUndeliveredRowQueued(t *testing.T) {
	db := openAppEnvDB(t)
	tenant := fmt.Sprintf("relay-pg-%d", time.Now().UnixNano())
	cfg := appEnvConfig()
	cfg.EnvironmentManagement.CIRunnerBaseURL = unreachableCIRunnerURL
	mod := environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{DB: db, Config: cfg})
	cleanupAppEnvTenants(t, db, tenant)
	repo := adapters.NewPostgresRegistryAdapter(db)
	ctx := infradb.WithPlatformScope(context.Background())
	id := appendOutboxRow(t, ctx, repo, tenant)
	messaging.ConfigureRelay(messaging.RelaySettings{Interval: time.Second, Batch: 50})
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
