package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/adapters"
)

// A failover is approved once and cannot be aborted after approval or overwritten once finished.
func TestFailoverOperationIsClaimedOnce(t *testing.T) {
	repo, ctx := adapters.NewPostgresDRRepositoryAdapter(openDatabase(t)), context.Background()
	now := time.Now().UTC()
	id := uuid.NewString()
	op := contracts.DRFailoverOperationRecord{
		ID: id, PublicID: "dfo_" + id[:26], TenantID: uniqueTenant(), PlanID: uuid.NewString(), IncidentID: uuid.NewString(),
		Mode: "SWITCHOVER", Initiator: "first", State: contracts.StatusDeclared, StepResults: map[string]string{}, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.SaveFailoverOp(ctx, op))
	op.Approver = "second"
	require.NoError(t, repo.ClaimFailoverOp(ctx, op))
	require.Error(t, repo.ClaimFailoverOp(ctx, op))
	op.State = contracts.StatusAborted
	require.Error(t, repo.AbortFailoverOp(ctx, op))
	require.NoError(t, repo.UpdateFailoverOp(ctx, op))
	op.State = contracts.StatusFailedOver
	require.Error(t, repo.UpdateFailoverOp(ctx, op))
}

// An incident is approved once: a second approval cannot overwrite the first approver.
func TestIncidentIsApprovedOnce(t *testing.T) {
	repo, ctx := adapters.NewPostgresDRRepositoryAdapter(openDatabase(t)), context.Background()
	id := uuid.NewString()
	incident := contracts.DRIncidentRecord{
		ID: id, PublicID: "din_" + id[:26], TenantID: uniqueTenant(), PlanID: uuid.NewString(),
		DeclaredBy: "first", Scope: "ZONE", State: "PENDING_APPROVAL", CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.SaveIncident(ctx, incident))
	incident.SecondApprover, incident.State = "second", "DECLARED"
	require.NoError(t, repo.UpdateIncident(ctx, incident))
	require.Error(t, repo.UpdateIncident(ctx, incident))
}
