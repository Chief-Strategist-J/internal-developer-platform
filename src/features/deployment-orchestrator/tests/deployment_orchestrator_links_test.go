/*
TEST: DEPLOYMENT ORCHESTRATOR DATA LINKS (DO-ST-01, DO-RB-01, DO-RB-02, X-03)
Pure contract checks plus a memory-repository check of the previous good run lookup with two tenants.
*/
package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
)

func TestDO_ST_01_StrategyKindFromPlanType(t *testing.T) {
	require.Equal(t, "blue-green", contracts.StrategyFromPlanType("BLUE_GREEN"))
	require.Equal(t, "canary", contracts.StrategyFromPlanType(" CANARY "))
	require.Equal(t, "progressive-mesh", contracts.StrategyFromPlanType("PROGRESSIVE_MESH"))
}

func TestDO_ST_01_StrategyIDValidation(t *testing.T) {
	require.NoError(t, contracts.ValidateStrategyID("plan-123"))
	require.Error(t, contracts.ValidateStrategyID(" plan"))
	require.Error(t, contracts.ValidateStrategyID(strings.Repeat("a", contracts.MaxStrategyIDLen+1)))
}

func TestDO_RB_02_ReasonValidation(t *testing.T) {
	got, err := contracts.ValidateRollbackReason("  bad release ")
	require.NoError(t, err)
	require.Equal(t, "bad release", got)
	for _, bad := range []string{"", "  ", "a\nb", strings.Repeat("x", contracts.MaxRollbackReasonLen+1)} {
		_, err := contracts.ValidateRollbackReason(bad)
		require.Error(t, err)
	}
}

func TestDO_RB_01_RollbackRequestUsesPreviousRunData(t *testing.T) {
	prev := contracts.DeploymentRun{TenantID: "t1", ServiceName: "svc", Environment: "prod", ImageRepository: "r/x", ImageDigest: "sha256:aa", CommitSHA: "c1"}
	req := contracts.RollbackRequestFrom(prev, "drun_cur", "why")
	require.Equal(t, "sha256:aa", req.ImageDigest)
	require.Equal(t, "c1", req.CommitSHA)
	require.Equal(t, contracts.BuildModeLocal, req.BuildMode)
	require.Equal(t, "drun_cur", req.RolledBackFromRunID)
}

func TestDO_RB_01_PreviousReadyRunIsTenantAndSlotScoped(t *testing.T) {
	repo := adapters.NewMemoryOrchestratorRepository()
	ctx := context.Background()
	mk := func(id, tenant, env string, status contracts.RunStatus) {
		run := contracts.DeploymentRun{ID: id, TenantID: tenant, ServiceName: "svc", Environment: env, Status: status, ImageDigest: "sha256:" + id}
		require.NoError(t, repo.SaveRun(ctx, run))
	}
	mk("drun_00000000000000000000000001", "t1", "prod", contracts.RunStatusReady)
	mk("drun_00000000000000000000000002", "t1", "staging", contracts.RunStatusReady)
	mk("drun_00000000000000000000000003", "t2", "prod", contracts.RunStatusReady)
	mk("drun_00000000000000000000000004", "t1", "prod", contracts.RunStatusReady)
	prev, err := repo.GetPreviousReadyRun(ctx, "t1", "drun_00000000000000000000000004")
	require.NoError(t, err)
	require.NotNil(t, prev)
	require.Equal(t, "drun_00000000000000000000000001", prev.ID)
	none, err := repo.GetPreviousReadyRun(ctx, "t2", "drun_00000000000000000000000003")
	require.NoError(t, err)
	require.Nil(t, none)
}
