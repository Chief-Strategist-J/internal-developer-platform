/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD RULES (V.3 role 01, BR-DEC-01..04)

 1. Role:
    - Decides who may vote, until when, and when a record can be adopted or superseded.
 2. Invariants:
    - Pure: the caller passes the clock; zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func boundedText(field, value string, required bool) (string, error) {
	value = strings.TrimSpace(value)
	if required && value == "" {
		return "", sharedErrors.NewValidationError(field + " is required").At(field)
	}
	if utf8.RuneCountInString(value) > contracts.MaxDecisionTextLen {
		return "", sharedErrors.NewValidationError(fmt.Sprintf("%s allows at most %d characters", field, contracts.MaxDecisionTextLen)).At(field)
	}
	return value, nil
}

func PrepareDecisionRequest(req contracts.CreateDecisionRecordRequest, now time.Time) (contracts.CreateDecisionRecordRequest, error) {
	var err error
	if req.Title, err = boundedText("title", req.Title, true); err != nil {
		return req, err
	}
	if req.ChangeClass, err = boundedText("changeClass", req.ChangeClass, true); err != nil {
		return req, err
	}
	if req.SubjectRef, err = boundedText("subjectRef", req.SubjectRef, false); err != nil {
		return req, err
	}
	seen := map[string]bool{}
	for _, id := range req.VoterIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			return req, sharedErrors.NewValidationError("voterIds must be non-empty and unique").At("voterIds")
		}
		seen[id] = true
	}
	if req.Quorum < 1 || req.Quorum > len(req.VoterIDs) {
		return req, sharedErrors.NewValidationError("quorum must be between 1 and the number of voters").At("quorum")
	}
	if !req.Deadline.After(now) {
		return req, sharedErrors.NewValidationError("deadline must be in the future").At("deadline")
	}
	return req, nil
}

func NewDecisionRecord(req contracts.CreateDecisionRecordRequest, members []contracts.Member, previous *contracts.DecisionRecord) (contracts.DecisionRecord, error) {
	rec := contracts.DecisionRecord{VersionNo: 1, Title: req.Title, ChangeClass: req.ChangeClass, SubjectRef: req.SubjectRef,
		Quorum: req.Quorum, Deadline: req.Deadline.UTC(), Status: contracts.DecisionOpen}
	names := map[string]string{}
	for _, m := range members {
		names[m.ID] = m.Name
	}
	for _, id := range req.VoterIDs {
		name, ok := names[id]
		if !ok {
			return rec, sharedErrors.NewRuleViolationError(contracts.RuleDecisionMember, "every voter must be an active member of the tenant")
		}
		rec.Voters = append(rec.Voters, contracts.DecisionVoter{ID: id, Name: name})
	}
	if previous == nil {
		return rec, nil
	}
	if previous.Status != contracts.DecisionAdopted {
		return rec, sharedErrors.NewRuleViolationError(contracts.RuleDecisionSupersedes, "only an adopted record can be superseded")
	}
	rec.SupersedesID, rec.VersionNo = previous.ID, previous.VersionNo+1
	return rec, nil
}

func isVoter(rec contracts.DecisionRecord, id string) bool {
	for _, v := range rec.Voters {
		if v.ID == id {
			return true
		}
	}
	return false
}

func CastVote(rec contracts.DecisionRecord, actorID string, req contracts.CastVoteRequest, now time.Time) (contracts.DecisionVoter, error) {
	vote := contracts.DecisionVoter{ID: actorID, Choice: req.Choice, CastAt: &now}
	if !isVoter(rec, actorID) {
		return vote, sharedErrors.NewForbiddenError("only an eligible voter can vote on this record")
	}
	if rec.Status != contracts.DecisionOpen || !now.Before(rec.Deadline) {
		return vote, sharedErrors.NewConflictError("voting on this record is closed")
	}
	if req.Choice != contracts.VoteYes && req.Choice != contracts.VoteNo && req.Choice != contracts.VoteAbstain {
		return vote, sharedErrors.NewValidationError("choice must be YES, NO or ABSTAIN").At("choice")
	}
	var err error
	vote.Comment, err = boundedText("comment", req.Comment, req.Choice == contracts.VoteNo)
	return vote, err
}

func TallyVotes(voters []contracts.DecisionVoter) contracts.DecisionTally {
	var t contracts.DecisionTally
	for _, v := range voters {
		switch v.Choice {
		case contracts.VoteYes:
			t.Yes++
		case contracts.VoteNo:
			t.No++
		case contracts.VoteAbstain:
			t.Abstain++
		}
	}
	return t
}

func AdoptDecision(rec contracts.DecisionRecord, actorID string, req contracts.AdoptDecisionRequest, now time.Time) (contracts.DecisionRecord, error) {
	if rec.Status != contracts.DecisionOpen {
		return rec, sharedErrors.NewConflictError("this record is already adopted")
	}
	if TallyVotes(rec.Voters).Yes < rec.Quorum {
		return rec, sharedErrors.NewRuleViolationError(contracts.RuleDecisionQuorum, "the quorum of yes votes is not met")
	}
	rationale, err := boundedText("rationale", req.Rationale, true)
	if err != nil {
		return rec, err
	}
	if !isVoter(rec, req.FollowUpOwnerID) {
		return rec, sharedErrors.NewRuleViolationError(contracts.RuleDecisionOwner, "the follow-up owner must be an eligible voter of this record")
	}
	rec.Status, rec.Rationale, rec.FollowUpOwnerID = contracts.DecisionAdopted, rationale, req.FollowUpOwnerID
	rec.AdoptedBy, rec.AdoptedAt = actorID, &now
	return rec, nil
}

func ViewDecision(rec contracts.DecisionRecord, viewerID string, now time.Time) contracts.DecisionRecord {
	rec.Tally = TallyVotes(rec.Voters)
	rec.VotingClosed = rec.Status != contracts.DecisionOpen || !now.Before(rec.Deadline)
	rec.ViewerEligible = isVoter(rec, viewerID)
	return rec
}
