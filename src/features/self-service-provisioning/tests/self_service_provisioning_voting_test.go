package tests

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
)

func TestVotingLimitsHoldUnderConcurrentVotes(t *testing.T) {
	db := openDatabase(t)
	svc := service.NewVotingService(adapters.NewPostgresVotingAdapter(db), func(prefix string) string { return prefix + uniqueSuffix() })
	ctx, tenant := context.Background(), "tenant-voting-"+uniqueSuffix()
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM self_service_provisioning.votes WHERE tenant_id = $1`, tenant)
		_, _ = db.Exec(`DELETE FROM self_service_provisioning.voting_items WHERE tenant_id = $1`, tenant)
		_, _ = db.Exec(`DELETE FROM self_service_provisioning.voting_rounds WHERE tenant_id = $1`, tenant)
	})

	round, err := svc.Create(ctx, tenant, "creator", contracts.VotingRoundRequest{
		Title: "Offsite", VotesPerPerson: 3, MaxVotesPerItem: 2, ClosesAt: time.Now().Add(time.Hour),
		Items: []contracts.VotingItemRequest{{Title: "Cabin"}, {Title: "Cooking"}},
	})
	require.NoError(t, err)
	ref := contracts.VoteRef{TenantID: tenant, VoterID: "voter", RoundID: round.ID, ItemID: round.Items[0].ID}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.ChangeVote(ctx, ref, 1)
		}()
	}
	wg.Wait()

	other := ref
	other.ItemID = round.Items[1].ID
	after, err := svc.ChangeVote(ctx, other, 1)
	require.NoError(t, err)
	require.Equal(t, 2, after.Items[0].MyVotes, "per item limit")
	_, err = svc.ChangeVote(ctx, other, 1)
	require.Error(t, err, "per person limit")

	after, err = svc.ChangeVote(ctx, ref, -1)
	require.NoError(t, err)
	require.Equal(t, 1, after.Items[0].MyVotes)
}
