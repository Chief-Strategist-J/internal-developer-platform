/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD RULE TESTS (V.3 role 12, BR-DEC)

1. Purpose:
   - Pins who can vote, when voting closes, and when a record can be adopted or superseded.
2. Invariants:
   - Pure functions only, no doubles; zero inline comments below this header.
*/

package tests

import (
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
)

func decisionRequest(now time.Time) contracts.CreateDecisionRecordRequest {
	return contracts.CreateDecisionRecordRequest{Title: "Change", ChangeClass: "rollout", VoterIDs: []string{"a", "b"}, Quorum: 1, Deadline: now.Add(time.Hour)}
}

func openDecision(now time.Time) contracts.DecisionRecord {
	return contracts.DecisionRecord{Status: contracts.DecisionOpen, Quorum: 1, Deadline: now.Add(time.Hour), Voters: []contracts.DecisionVoter{{ID: "a"}, {ID: "b"}}}
}

func TestDecisionRequestRefusals(t *testing.T) {
	now := time.Now()
	for name, mutate := range map[string]func(*contracts.CreateDecisionRecordRequest){
		"quorum above voters": func(r *contracts.CreateDecisionRecordRequest) { r.Quorum = 3 },
		"quorum zero":         func(r *contracts.CreateDecisionRecordRequest) { r.Quorum = 0 },
		"duplicate voter":     func(r *contracts.CreateDecisionRecordRequest) { r.VoterIDs = []string{"a", "a"} },
		"past deadline":       func(r *contracts.CreateDecisionRecordRequest) { r.Deadline = now },
		"blank title":         func(r *contracts.CreateDecisionRecordRequest) { r.Title = " " },
	} {
		req := decisionRequest(now)
		mutate(&req)
		if _, err := rules.PrepareDecisionRequest(req, now); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := rules.PrepareDecisionRequest(decisionRequest(now), now); err != nil {
		t.Fatalf("valid request refused: %v", err)
	}
}

func TestDecisionVotersAndSupersede(t *testing.T) {
	req := decisionRequest(time.Now())
	members := []contracts.Member{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
	if _, err := rules.NewDecisionRecord(req, members[:1], nil); err == nil {
		t.Fatal("a non-member voter was accepted")
	}
	open := openDecision(time.Now())
	if _, err := rules.NewDecisionRecord(req, members, &open); err == nil {
		t.Fatal("an open record was superseded")
	}
	adopted := contracts.DecisionRecord{ID: "dec_1", VersionNo: 1, Status: contracts.DecisionAdopted}
	next, err := rules.NewDecisionRecord(req, members, &adopted)
	if err != nil || next.VersionNo != 2 || next.SupersedesID != "dec_1" {
		t.Fatalf("supersede: %+v %v", next, err)
	}
}

func TestDecisionVoteRefusals(t *testing.T) {
	now := time.Now()
	yes := contracts.CastVoteRequest{Choice: contracts.VoteYes}
	if _, err := rules.CastVote(openDecision(now), "z", yes, now); err == nil {
		t.Fatal("an ineligible voter voted")
	}
	if _, err := rules.CastVote(openDecision(now), "a", yes, now.Add(time.Hour)); err == nil {
		t.Fatal("a vote at the deadline was accepted")
	}
	adopted := openDecision(now)
	adopted.Status = contracts.DecisionAdopted
	if _, err := rules.CastVote(adopted, "a", yes, now); err == nil {
		t.Fatal("a vote after adoption was accepted")
	}
	if _, err := rules.CastVote(openDecision(now), "a", contracts.CastVoteRequest{Choice: contracts.VoteNo, Comment: " "}, now); err == nil {
		t.Fatal("a dissent without a comment was accepted")
	}
	if _, err := rules.CastVote(openDecision(now), "a", yes, now); err != nil {
		t.Fatalf("valid vote refused: %v", err)
	}
}

func TestDecisionAdoption(t *testing.T) {
	now := time.Now()
	rec := openDecision(now)
	req := contracts.AdoptDecisionRequest{Rationale: "because", FollowUpOwnerID: "b"}
	if _, err := rules.AdoptDecision(rec, "a", req, now); err == nil {
		t.Fatal("adopted without quorum")
	}
	rec.Voters[0].Choice = contracts.VoteYes
	if _, err := rules.AdoptDecision(rec, "a", contracts.AdoptDecisionRequest{Rationale: "because", FollowUpOwnerID: "z"}, now); err == nil {
		t.Fatal("a non-voter became follow-up owner")
	}
	adopted, err := rules.AdoptDecision(rec, "a", req, now)
	if err != nil || adopted.Status != contracts.DecisionAdopted {
		t.Fatalf("adopt: %v", err)
	}
	if _, err := rules.AdoptDecision(adopted, "a", req, now); err == nil {
		t.Fatal("adopted twice")
	}
}
