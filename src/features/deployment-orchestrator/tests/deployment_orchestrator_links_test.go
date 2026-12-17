/*
TEST: DEPLOYMENT ORCHESTRATOR DATA LINKS (DO-ST-01, DO-RB-01, DO-RB-02, X-03)
Pure contract checks plus a Postgres check of the previous good run lookup with two tenants.
*/
package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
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
	env := newEnv(t)
	repo := env.repo
	ctx := context.Background()
	t1, t2 := env.tenant("t1"), env.tenant("t2")
	mk := func(n int, tenant, environment string) {
		run := env.run(tenant, n, contracts.RunStatusReady, func(r *contracts.DeploymentRun) {
			r.Environment, r.ImageDigest = environment, sha256Of(n)
		})
		require.NoError(t, repo.SaveRun(ctx, run))
	}
	mk(1, t1, "prod")
	mk(2, t1, "staging")
	mk(3, t2, "prod")
	mk(4, t1, "prod")
	prev, err := repo.GetPreviousReadyRun(ctx, t1, env.runID(4))
	require.NoError(t, err)
	require.NotNil(t, prev)
	require.Equal(t, env.runID(1), prev.ID)
	none, err := repo.GetPreviousReadyRun(ctx, t2, env.runID(3))
	require.NoError(t, err)
	require.Nil(t, none)
}
