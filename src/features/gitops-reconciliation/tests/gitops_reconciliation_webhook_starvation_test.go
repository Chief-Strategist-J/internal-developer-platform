package tests

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"

	"github.com/stretchr/testify/require"
)

func TestFailedWebhookDoesNotStarveNewerWebhook(t *testing.T) {
	ctx := context.Background()
	repo := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	tenant := unique("tenant")

	save := func(id string, receivedAt time.Time) {
		require.NoError(t, repo.SaveWebhookInboxWithOutbox(ctx, contracts.WebhookInboxRecord{
			TenantID: tenant, ID: id, DeliveryKey: id, Body: []byte("{}"),
			ReceivedAt: receivedAt, ExpiresAt: receivedAt.Add(time.Hour),
		}, contracts.OutboxEvent{
			ID: unique("evt"), TenantID: tenant, AggregateID: id,
			EventType: contracts.OutboxEventWebhookReceived, OccurredAt: receivedAt,
		}))
		t.Cleanup(func() { _ = repo.MarkWebhookProcessed(ctx, tenant, id) })
	}

	now := time.Now().UTC()
	failed, fresh := unique("failed"), unique("fresh")
	save(failed, now.Add(-time.Minute))
	save(fresh, now)
	require.NoError(t, repo.MarkWebhookFailed(ctx, tenant, failed))

	items, err := repo.FetchPendingWebhooks(ctx, 0, math.MaxInt32)
	require.NoError(t, err)
	position := func(id string) int {
		return slices.IndexFunc(items, func(r contracts.WebhookInboxRecord) bool { return r.ID == id })
	}
	require.GreaterOrEqual(t, position(fresh), 0)
	require.Greater(t, position(failed), position(fresh))

	items, err = repo.FetchPendingWebhooks(ctx, 1, math.MaxInt32)
	require.NoError(t, err)
	require.Equal(t, -1, position(failed), "a webhook that used up its attempts is not fetched again")
	require.GreaterOrEqual(t, position(fresh), 0)
}
