/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD SERVICE (V.3 role 07, BR-DEC-01..04)

 1. Role:
    - Creates, votes on and adopts decision records; audits each change before it is written.
 2. Invariants:
    - Fails closed without the directory or the audit trail; zero inline comments below this header.
*/
package service

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type DecisionRecordService struct {
	repo    ports.DecisionRecordRepositoryPort
	members ports.MemberDirectoryPort
	audit   ports.OperationAuditPort
}

func NewDecisionRecordService(repo ports.DecisionRecordRepositoryPort, members ports.MemberDirectoryPort, audit ports.OperationAuditPort) *DecisionRecordService {
	return &DecisionRecordService{repo: repo, members: members, audit: audit}
}

func (s *DecisionRecordService) record(ctx context.Context, tenantID, actorID, verb, id string) error {
	if s.audit == nil || s.audit.Record(ctx, tenantID, actorID, verb, "decision_record", id) != nil {
		return sharedErrors.NewDownstreamUnavailableError("the change was not made because it could not be audited")
	}
	return nil
}

func (s *DecisionRecordService) directory() (ports.MemberDirectoryPort, error) {
	if s.members == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("the member directory is not available")
	}
	return s.members, nil
}

func (s *DecisionRecordService) ListMembers(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.Member, error) {
	dir, err := s.directory()
	if err != nil {
		return nil, err
	}
	return dir.ListMembers(ctx, tenantID, cursor, limit)
}

func (s *DecisionRecordService) Get(ctx context.Context, tenantID, viewerID, id string) (contracts.DecisionRecord, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_decision_record.service", func(ctx context.Context) (contracts.DecisionRecord, error) {
		rec, err := s.repo.GetDecisionRecord(ctx, tenantID, id)
		return rules.ViewDecision(rec, viewerID, time.Now().UTC()), err
	})
}

func (s *DecisionRecordService) List(ctx context.Context, tenantID, viewerID, lastID string, limit int) ([]contracts.DecisionRecord, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_decision_records.service", func(ctx context.Context) ([]contracts.DecisionRecord, error) {
		items, err := s.repo.ListDecisionRecords(ctx, tenantID, lastID, limit)
		for i := range items {
			items[i] = rules.ViewDecision(items[i], viewerID, time.Now().UTC())
		}
		return items, err
	})
}

func (s *DecisionRecordService) Create(ctx context.Context, tenantID, actorID string, req contracts.CreateDecisionRecordRequest) (contracts.DecisionRecord, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.create_decision_record.service", func(ctx context.Context) (contracts.DecisionRecord, error) {
		rec, err := s.draft(ctx, tenantID, req)
		if err != nil {
			return rec, err
		}
		rec.ID, rec.TenantID, rec.CreatedBy = newAppHexID("dec"), tenantID, actorID
		if err := s.record(ctx, tenantID, actorID, "decision-record.create", rec.ID); err != nil {
			return rec, err
		}
		if err := s.repo.InsertDecisionRecord(ctx, rec); err != nil {
			return rec, err
		}
		return s.Get(ctx, tenantID, actorID, rec.ID)
	})
}

func (s *DecisionRecordService) draft(ctx context.Context, tenantID string, req contracts.CreateDecisionRecordRequest) (contracts.DecisionRecord, error) {
	req, err := rules.PrepareDecisionRequest(req, time.Now().UTC())
	if err != nil {
		return contracts.DecisionRecord{}, err
	}
	dir, err := s.directory()
	if err != nil {
		return contracts.DecisionRecord{}, err
	}
	members, err := dir.MembersByID(ctx, tenantID, req.VoterIDs)
	if err != nil {
		return contracts.DecisionRecord{}, err
	}
	var previous *contracts.DecisionRecord
	if req.SupersedesID != "" {
		found, err := s.repo.GetDecisionRecord(ctx, tenantID, req.SupersedesID)
		if err != nil {
			return contracts.DecisionRecord{}, err
		}
		previous = &found
	}
	return rules.NewDecisionRecord(req, members, previous)
}

func (s *DecisionRecordService) Vote(ctx context.Context, rec contracts.DecisionRecord, actorID string, req contracts.CastVoteRequest) (contracts.DecisionRecord, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.vote_decision_record.service", func(ctx context.Context) (contracts.DecisionRecord, error) {
		vote, err := rules.CastVote(rec, actorID, req, time.Now().UTC())
		if err != nil {
			return rec, err
		}
		if err := s.record(ctx, rec.TenantID, actorID, "decision-record.vote", rec.ID); err != nil {
			return rec, err
		}
		if err := s.repo.SaveDecisionVote(ctx, rec, vote); err != nil {
			return rec, err
		}
		return s.Get(ctx, rec.TenantID, actorID, rec.ID)
	})
}

func (s *DecisionRecordService) Adopt(ctx context.Context, rec contracts.DecisionRecord, actorID string, req contracts.AdoptDecisionRequest) (contracts.DecisionRecord, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adopt_decision_record.service", func(ctx context.Context) (contracts.DecisionRecord, error) {
		next, err := rules.AdoptDecision(rec, actorID, req, time.Now().UTC())
		if err != nil {
			return rec, err
		}
		if err := s.requireActiveOwner(ctx, rec.TenantID, next.FollowUpOwnerID); err != nil {
			return rec, err
		}
		if err := s.record(ctx, rec.TenantID, actorID, "decision-record.adopt", rec.ID); err != nil {
			return rec, err
		}
		if err := s.repo.AdoptDecisionRecord(ctx, next); err != nil {
			return rec, err
		}
		return s.Get(ctx, rec.TenantID, actorID, rec.ID)
	})
}

func (s *DecisionRecordService) requireActiveOwner(ctx context.Context, tenantID, ownerID string) error {
	dir, err := s.directory()
	if err != nil {
		return err
	}
	active, err := dir.MembersByID(ctx, tenantID, []string{ownerID})
	if err != nil {
		return err
	}
	if len(active) == 0 {
		return sharedErrors.NewRuleViolationError(contracts.RuleDecisionOwner, "the follow-up owner must be an active member")
	}
	return nil
}
