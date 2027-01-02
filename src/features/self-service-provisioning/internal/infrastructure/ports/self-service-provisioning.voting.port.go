/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING PORT

 1. Role:
    - Persistence of voting rounds and votes; ChangeVote enforces the budget atomically.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
)

type VotingPort interface {
	ListRounds(ctx context.Context, tenantID, voterID, roundID string) ([]contracts.VotingRound, error)
	CreateRound(ctx context.Context, tenantID string, round contracts.VotingRound) error
	ChangeVote(ctx context.Context, ref contracts.VoteRef, delta int) error
}
