/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD POSTGRES TESTS (V.3 role 12, BR-DEC)

1. Purpose:
   - Pins the database guards: tenant isolation, version races, deadline, immutability and single successor.
2. Invariants:
   - Real Postgres only, skipped when DATABASE_URL is unset; zero inline comments below this header.
*/

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

func newDecision(tenant string, deadline time.Time) contracts.DecisionRecord {
	return contracts.DecisionRecord{
		ID: "dec_" + uuid.NewString(), TenantID: tenant, VersionNo: 1, Title: "Change", ChangeClass: "rollout", Quorum: 1,
		Deadline: deadline, CreatedBy: "a", Voters: []contracts.DecisionVoter{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}},
	}
}

func TestDecisionRecordPostgresGuards(t *testing.T) {
	e := newEnv(t)
	ctx, tenant := context.Background(), e.tenant("dec")
	rec := newDecision(tenant, time.Now().Add(time.Hour))
	if err := e.repo.InsertDecisionRecord(ctx, rec); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := e.repo.GetDecisionRecord(ctx, e.tenant("other"), rec.ID); err == nil {
		t.Fatal("another tenant read the record")
	}
	got, err := e.repo.GetDecisionRecord(ctx, tenant, rec.ID)
	if err != nil || len(got.Voters) != 2 {
		t.Fatalf("get: %+v %v", got, err)
	}
	if err := e.repo.SaveDecisionVote(ctx, got, contracts.DecisionVoter{ID: "a", Choice: contracts.VoteNo, Comment: "gap"}); err != nil {
		t.Fatalf("vote: %v", err)
	}
	if err := e.repo.SaveDecisionVote(ctx, got, contracts.DecisionVoter{ID: "a", Choice: contracts.VoteYes}); err == nil {
		t.Fatal("a stale version wrote a vote")
	}
	got, _ = e.repo.GetDecisionRecord(ctx, tenant, rec.ID)
	if err := e.repo.SaveDecisionVote(ctx, got, contracts.DecisionVoter{ID: "a", Choice: contracts.VoteYes}); err != nil {
		t.Fatalf("change vote: %v", err)
	}
	got, _ = e.repo.GetDecisionRecord(ctx, tenant, rec.ID)
	got.Rationale, got.FollowUpOwnerID, got.AdoptedBy = "because", "b", "a"
	if err := e.repo.AdoptDecisionRecord(ctx, got); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	if err := e.repo.AdoptDecisionRecord(ctx, got); err == nil {
		t.Fatal("adopted twice")
	}
	if _, err := e.db.Exec(`UPDATE deployment_orchestrator.decision_voters SET choice = 'ABSTAIN' WHERE tenant_id = $1 AND record_id = $2`, tenant, rec.ID); err == nil {
		t.Fatal("votes of an adopted record changed")
	}
	if _, err := e.db.Exec(`UPDATE deployment_orchestrator.decision_records SET rationale = 'x' WHERE tenant_id = $1 AND id = $2`, tenant, rec.ID); err == nil {
		t.Fatal("an adopted record changed")
	}
	next := newDecision(tenant, time.Now().Add(time.Hour))
	next.VersionNo, next.SupersedesID = 2, rec.ID
	if err := e.repo.InsertDecisionRecord(ctx, next); err != nil {
		t.Fatalf("supersede: %v", err)
	}
	second := newDecision(tenant, time.Now().Add(time.Hour))
	second.VersionNo, second.SupersedesID = 2, rec.ID
	if err := e.repo.InsertDecisionRecord(ctx, second); err == nil {
		t.Fatal("a record was superseded twice")
	}
}

func TestDecisionRecordPostgresClosedVoting(t *testing.T) {
	e := newEnv(t)
	ctx, tenant := context.Background(), e.tenant("closed")
	rec := newDecision(tenant, time.Now().Add(-time.Minute))
	if err := e.repo.InsertDecisionRecord(ctx, rec); err != nil {
		t.Fatalf("insert: %v", err)
	}
	rec.Version = 1
	if err := e.repo.SaveDecisionVote(ctx, rec, contracts.DecisionVoter{ID: "a", Choice: contracts.VoteYes}); err == nil {
		t.Fatal("the database accepted a vote after the deadline")
	}
	dup := newDecision(tenant, time.Now().Add(time.Hour))
	dup.Voters = []contracts.DecisionVoter{{ID: "a", Name: "A"}, {ID: "a", Name: "A"}}
	if err := e.repo.InsertDecisionRecord(ctx, dup); err == nil {
		t.Fatal("a duplicate voter was stored")
	}
}
