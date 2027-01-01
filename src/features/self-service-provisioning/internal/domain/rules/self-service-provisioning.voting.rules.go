/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING RULES

 1. Role:
    - Round creation input and the vote budget; limits come from the round's creator.
 2. Invariants:
    - Zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"math"
	"strings"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func ValidateVotingRound(req contracts.VotingRoundRequest, now time.Time) error {
	if !votingText(req.Title) {
		return sharederrors.NewValidationError("title is required, without surrounding spaces").At("title")
	}
	if req.VotesPerPerson < 1 || req.VotesPerPerson > math.MaxInt32 {
		return sharederrors.NewValidationError("votesPerPerson must be a positive whole number").At("votesPerPerson")
	}
	if req.MaxVotesPerItem < 1 || req.MaxVotesPerItem > req.VotesPerPerson {
		return sharederrors.NewValidationError("maxVotesPerItem must be between 1 and votesPerPerson").At("maxVotesPerItem")
	}
	if !req.ClosesAt.After(now) {
		return sharederrors.NewValidationError("closesAt must be in the future").At("closesAt")
	}
	if len(req.Items) == 0 {
		return sharederrors.NewValidationError("items is required").At("items")
	}
	for _, item := range req.Items {
		if !votingText(item.Title) || strings.ContainsRune(item.Description, 0) {
			return sharederrors.NewValidationError("every item needs a title, without surrounding spaces").At("items")
		}
	}
	return nil
}

func votingText(v string) bool {
	return v != "" && v == strings.TrimSpace(v) && !strings.ContainsRune(v, 0)
}

func CheckVote(b contracts.VoteBudget, delta int) error {
	switch {
	case b.Closed:
		return sharederrors.NewConflictError("Voting is closed.")
	case delta < 0 && b.OnItem == 0:
		return sharederrors.NewConflictError("You have no vote on this idea to take back.")
	case delta > 0 && b.OnItem >= b.MaxVotesPerItem:
		return sharederrors.NewConflictError(fmt.Sprintf("Each idea can take at most %d of your %d votes. Put this vote on another idea.", b.MaxVotesPerItem, b.VotesPerPerson))
	case delta > 0 && b.Placed >= b.VotesPerPerson:
		return sharederrors.NewConflictError(fmt.Sprintf("You have placed all %d of your votes. Take one back first.", b.VotesPerPerson))
	}
	return nil
}
