/*
TEST: DEPLOYMENT ORCHESTRATOR ROLLBACK TARGET AND IDEMPOTENCY (DO-RB-01, DO-RB-03)
Target selection table tests over the Postgres repository and a goroutine race on RollbackDeployment with two tenants.
Written but not run in the authoring session (builds were frozen by the owner); zero sleeps.
*/
package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	rbWorkers = 8
	rbDigestA = 10
	rbDigestB = 11
	rbDigestC = 12
	rbDigestF = 15
)

const rbTenantStride = 10

var rbBase = time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)

type rbSeed struct {
	n      int
	tenant string
	digest int
	from   int
	minute int
}

func rbSave(t *testing.T, env *doEnv, s rbSeed) {
	t.Helper()
	run := env.run(env.tenant(s.tenant), s.n, contracts.RunStatusReady, func(r *contracts.DeploymentRun) {
		r.ServiceName, r.ImageRepository, r.ImageDigest = "orders-api", "registry.example/orders", sha256Of(s.digest)
		r.CreatedAt = rbBase.Add(time.Duration(s.minute) * time.Minute)
		r.UpdatedAt = r.CreatedAt
		if s.from != 0 {
			r.RolledBackFromRunID = env.runID(s.from)
		}
	})
	require.NoError(t, env.repo.SaveRun(context.Background(), run))
}

func TestDO_RB_01_PreviousReadyRunTargetSelection(t *testing.T) {
	cases := []struct {
		name   string
		seeds  []rbSeed
		tenant string
		cur    int
		want   int
	}{
		{"rollback of rollback never returns the rolled back run", []rbSeed{
			{1, "t1", rbDigestA, 0, 1}, {2, "t1", rbDigestB, 0, 2}, {3, "t1", rbDigestA, 2, 3},
		}, "t1", 3, 0},
		{"same digest as current is skipped", []rbSeed{
			{1, "t1", rbDigestA, 0, 1}, {2, "t1", rbDigestB, 0, 2}, {3, "t1", rbDigestB, 0, 3},
		}, "t1", 3, 1},
		{"no previous different good run", []rbSeed{
			{1, "t1", rbDigestA, 0, 1}, {2, "t1", rbDigestA, 0, 2},
		}, "t1", 2, 0},
		{"rollback runs are never targets", []rbSeed{
			{1, "t1", rbDigestA, 0, 1}, {2, "t1", rbDigestB, 0, 2}, {3, "t1", rbDigestA, 2, 3}, {4, "t1", rbDigestC, 0, 4},
		}, "t1", 4, 2},
		{"other tenant runs are ignored", []rbSeed{
			{1, "t2", rbDigestF, 0, 1}, {2, "t1", rbDigestA, 0, 2}, {3, "t1", rbDigestB, 0, 3},
		}, "t1", 3, 2},
		{"created_at tie breaks on id descending", []rbSeed{
			{1, "t1", rbDigestA, 0, 1}, {2, "t1", rbDigestB, 0, 1}, {3, "t1", rbDigestC, 0, 2},
		}, "t1", 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t)
			for _, s := range tc.seeds {
				rbSave(t, env, s)
			}
			got, err := env.repo.GetPreviousReadyRun(context.Background(), env.tenant(tc.tenant), env.runID(tc.cur))
			require.NoError(t, err)
			if tc.want == 0 {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.Equal(t, env.runID(tc.want), got.ID)
		})
	}
}

func rbService2(env *doEnv) *service.DeploymentOrchestratorService {
	return service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, &pbRollout{})
}

func TestDO_RB_01_RollbackWithoutDifferentTargetIsRuleViolation(t *testing.T) {
	env := newEnv(t)
	rbSave(t, env, rbSeed{1, "t1", rbDigestA, 0, 1})
	rbSave(t, env, rbSeed{2, "t1", rbDigestA, 0, 2})
	_, created, err := rbService2(env).RollbackDeployment(context.Background(), env.tenant("t1"), env.runID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	var appErr *sharedErrors.ApplicationError
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, 422, appErr.StatusCode)
	require.Equal(t, contracts.RuleRollbackNoTarget, appErr.RuleID)
	require.False(t, created)
}

func TestDO_RB_03_ConcurrentRollbackCreatesOneLiveRun(t *testing.T) {
	env := newEnv(t)
	for i, tenant := range []string{"t1", "t2"} {
		rbSave(t, env, rbSeed{i*rbTenantStride + 1, tenant, rbDigestA, 0, 1})
		rbSave(t, env, rbSeed{i*rbTenantStride + 2, tenant, rbDigestB, 0, 2})
	}
	svc := rbService2(env)
	for i, tenant := range []string{"t1", "t2"} {
		ids, createdCount := rbRace(t, svc, env, env.tenant(tenant), env.runID(i*rbTenantStride+2))
		require.Equal(t, 1, createdCount)
		require.Len(t, ids, 1)
		live := rbLiveRollbacks(t, env, env.tenant(tenant), env.runID(i*rbTenantStride+2))
		require.Len(t, live, 1)
		require.Equal(t, sha256Of(rbDigestA), live[0].ImageDigest)
	}
}

func rbRace(t *testing.T, svc *service.DeploymentOrchestratorService, env *doEnv, tenant, source string) (map[string]bool, int) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	var mu sync.Mutex
	ids := map[string]bool{}
	created := 0
	errs := make([]error, rbWorkers)
	for i := 0; i < rbWorkers; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			<-start
			run, isNew, err := svc.RollbackDeployment(context.Background(), tenant, source, "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
			mu.Lock()
			defer mu.Unlock()
			errs[slot] = err
			if err == nil {
				ids[run.ID] = true
			}
			if isNew {
				created++
			}
		}(i)
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	return ids, created
}

func rbLiveRollbacks(t *testing.T, env *doEnv, tenant, source string) []contracts.DeploymentRun {
	t.Helper()
	runs, err := env.repo.ListRuns(context.Background(), tenant)
	require.NoError(t, err)
	var live []contracts.DeploymentRun
	for _, run := range runs {
		open := run.Status != contracts.RunStatusFailed && run.Status != contracts.RunStatusBlocked
		if run.RolledBackFromRunID == source && open {
			live = append(live, run)
		}
	}
	return live
}

func TestDO_RB_03_RepeatedRollbackIsIdempotentAndTenantsAreIndependent(t *testing.T) {
	env := newEnv(t)
	for i, tenant := range []string{"t1", "t2"} {
		rbSave(t, env, rbSeed{i*rbTenantStride + 1, tenant, rbDigestA, 0, 1})
		rbSave(t, env, rbSeed{i*rbTenantStride + 2, tenant, rbDigestB, 0, 2})
	}
	svc := rbService2(env)
	t1, t2 := env.tenant("t1"), env.tenant("t2")
	first, created, err := svc.RollbackDeployment(context.Background(), t1, env.runID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.True(t, created)
	again, created, err := svc.RollbackDeployment(context.Background(), t1, env.runID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.ID, again.ID)
	other, created, err := svc.RollbackDeployment(context.Background(), t2, env.runID(rbTenantStride+2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, first.ID, other.ID)
}
