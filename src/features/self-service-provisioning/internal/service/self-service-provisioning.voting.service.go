/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING SERVICE

 1. Role:
    - Creates rounds and places or takes back one vote; the caller is the voter.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	spanSvcListVotingRounds  = "self_service.service.list_voting_rounds"
	spanSvcCreateVotingRound = "self_service.service.create_voting_round"
	spanSvcChangeVote        = "self_service.service.change_vote"
)

type VotingService struct {
	repo  ports.VotingPort
	newID func(prefix string) string
}

func NewVotingService(repo ports.VotingPort, newID func(prefix string) string) *VotingService {
	return &VotingService{repo: repo, newID: newID}
}

func (s *VotingService) List(ctx context.Context, tenantID, voterID string) ([]contracts.VotingRound, error) {
	return instrument.SpanResult(ctx, spanSvcListVotingRounds, func(ctx context.Context) ([]contracts.VotingRound, error) {
		return s.repo.ListRounds(ctx, tenantID, voterID, "")
	})
}

func (s *VotingService) Create(ctx context.Context, tenantID, creatorID string, req contracts.VotingRoundRequest) (contracts.VotingRound, error) {
	return instrument.SpanResult(ctx, spanSvcCreateVotingRound, func(ctx context.Context) (contracts.VotingRound, error) {
		if err := rules.ValidateVotingRound(req, time.Now()); err != nil {
			return contracts.VotingRound{}, err
		}
		round := contracts.VotingRound{
			ID: s.newID("vr_"), Title: req.Title, VotesPerPerson: req.VotesPerPerson,
			MaxVotesPerItem: req.MaxVotesPerItem, ClosesAt: req.ClosesAt, CreatedBy: creatorID,
		}
		for _, item := range req.Items {
			round.Items = append(round.Items, contracts.VotingItem{ID: s.newID("vi_"), Title: item.Title, Description: item.Description})
		}
		if err := s.repo.CreateRound(ctx, tenantID, round); err != nil {
			return contracts.VotingRound{}, err
		}
		return s.round(ctx, tenantID, creatorID, round.ID)
	})
}

func (s *VotingService) ChangeVote(ctx context.Context, ref contracts.VoteRef, delta int) (contracts.VotingRound, error) {
	return instrument.SpanResult(ctx, spanSvcChangeVote, func(ctx context.Context) (contracts.VotingRound, error) {
		if err := s.repo.ChangeVote(ctx, ref, delta); err != nil {
			return contracts.VotingRound{}, err
		}
		return s.round(ctx, ref.TenantID, ref.VoterID, ref.RoundID)
	})
}

func (s *VotingService) round(ctx context.Context, tenantID, voterID, roundID string) (contracts.VotingRound, error) {
	rounds, err := s.repo.ListRounds(ctx, tenantID, voterID, roundID)
	if err != nil {
		return contracts.VotingRound{}, err
	}
	if len(rounds) == 0 {
		return contracts.VotingRound{}, sharedErrors.NewNotFoundError("voting round not found")
	}
	return rounds[0], nil
}
