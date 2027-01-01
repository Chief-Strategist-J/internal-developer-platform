/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD PORTS (V.3 role 04)

 1. Role:
    - Storage of decision records and the directory of tenant members who can be voters.
 2. Invariants:
    - Every write states the version it read; zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type DecisionRecordRepositoryPort interface {
	InsertDecisionRecord(ctx context.Context, rec contracts.DecisionRecord) error
	GetDecisionRecord(ctx context.Context, tenantID, id string) (contracts.DecisionRecord, error)
	ListDecisionRecords(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.DecisionRecord, error)
	SaveDecisionVote(ctx context.Context, rec contracts.DecisionRecord, vote contracts.DecisionVoter) error
	AdoptDecisionRecord(ctx context.Context, rec contracts.DecisionRecord) error
}

type MemberDirectoryPort interface {
	ListMembers(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.Member, error)
	MembersByID(ctx context.Context, tenantID string, ids []string) ([]contracts.Member, error)
}
