/*
TEST: DEPLOYMENT ORCHESTRATOR ROLLBACK TARGET AND IDEMPOTENCY (DO-RB-01, DO-RB-03)
Target selection table tests over the memory repository and a goroutine race on RollbackDeployment with two tenants.
Written but not run in the authoring session (builds were frozen by the owner); zero sleeps.
*/
package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	rbService     = "orders-api"
	rbEnvironment = "prod"
	rbWorkers     = 8
)

var rbBase = time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)

func rbID(n int) string {
	return fmt.Sprintf("drun_%026x", n)
}

func rbDigest(c string) string {
	return "sha256:" + strings.Repeat(c, 64)
}

type rbSeed struct {
	n      int
	tenant string
	digest string
	from   string
	minute int
}

func rbSave(t *testing.T, repo *adapters.MemoryOrchestratorRepository, s rbSeed) {
	t.Helper()
	at := rbBase.Add(time.Duration(s.minute) * time.Minute)
	run := contracts.DeploymentRun{
		ID: rbID(s.n), TenantID: s.tenant, ServiceName: rbService, Environment: rbEnvironment,
		ImageRepository: "registry.example/orders", ImageDigest: s.digest, Port: 8080, Replicas: 1,
		Status: contracts.RunStatusReady, BuildMode: contracts.BuildModeLocal, CreatedAt: at, UpdatedAt: at,
		RolledBackFromRunID: s.from,
	}
	require.NoError(t, repo.SaveRun(context.Background(), run))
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
			{1, "t1", rbDigest("a"), "", 1}, {2, "t1", rbDigest("b"), "", 2}, {3, "t1", rbDigest("a"), rbID(2), 3},
		}, "t1", 3, 0},
		{"same digest as current is skipped", []rbSeed{
			{1, "t1", rbDigest("a"), "", 1}, {2, "t1", rbDigest("b"), "", 2}, {3, "t1", rbDigest("b"), "", 3},
		}, "t1", 3, 1},
		{"no previous different good run", []rbSeed{
			{1, "t1", rbDigest("a"), "", 1}, {2, "t1", rbDigest("a"), "", 2},
		}, "t1", 2, 0},
		{"rollback runs are never targets", []rbSeed{
			{1, "t1", rbDigest("a"), "", 1}, {2, "t1", rbDigest("b"), "", 2}, {3, "t1", rbDigest("a"), rbID(2), 3}, {4, "t1", rbDigest("c"), "", 4},
		}, "t1", 4, 2},
		{"other tenant runs are ignored", []rbSeed{
			{1, "t2", rbDigest("f"), "", 1}, {2, "t1", rbDigest("a"), "", 2}, {3, "t1", rbDigest("b"), "", 3},
		}, "t1", 3, 2},
		{"created_at tie breaks on id descending", []rbSeed{
			{1, "t1", rbDigest("a"), "", 1}, {2, "t1", rbDigest("b"), "", 1}, {3, "t1", rbDigest("c"), "", 2},
		}, "t1", 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := adapters.NewMemoryOrchestratorRepository()
			for _, s := range tc.seeds {
				rbSave(t, repo, s)
			}
			got, err := repo.GetPreviousReadyRun(context.Background(), tc.tenant, rbID(tc.cur))
			require.NoError(t, err)
			if tc.want == 0 {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.Equal(t, rbID(tc.want), got.ID)
		})
	}
}

func rbService2(repo *adapters.MemoryOrchestratorRepository) *service.DeploymentOrchestratorService {
	return service.NewDeploymentOrchestratorService(repo, pbGates{}, nil, &pbRollout{})
}

func TestDO_RB_01_RollbackWithoutDifferentTargetIsRuleViolation(t *testing.T) {
	repo := adapters.NewMemoryOrchestratorRepository()
	rbSave(t, repo, rbSeed{1, "t1", rbDigest("a"), "", 1})
	rbSave(t, repo, rbSeed{2, "t1", rbDigest("a"), "", 2})
	_, created, err := rbService2(repo).RollbackDeployment(context.Background(), "t1", rbID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	var appErr *sharedErrors.ApplicationError
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, 422, appErr.StatusCode)
	require.Equal(t, contracts.RuleRollbackNoTarget, appErr.RuleID)
	require.False(t, created)
}

func TestDO_RB_03_ConcurrentRollbackCreatesOneLiveRun(t *testing.T) {
	repo := adapters.NewMemoryOrchestratorRepository()
	for _, tenant := range []string{"t1", "t2"} {
		rbSave(t, repo, rbSeed{1, tenant, rbDigest("a"), "", 1})
		rbSave(t, repo, rbSeed{2, tenant, rbDigest("b"), "", 2})
	}
	svc := rbService2(repo)
	for _, tenant := range []string{"t1", "t2"} {
		ids, createdCount := rbRace(t, svc, tenant)
		require.Equal(t, 1, createdCount)
		require.Len(t, ids, 1)
		live := rbLiveRollbacks(t, repo, tenant, rbID(2))
		require.Len(t, live, 1)
		require.Equal(t, rbDigest("a"), live[0].ImageDigest)
	}
}

func rbRace(t *testing.T, svc *service.DeploymentOrchestratorService, tenant string) (map[string]bool, int) {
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
			run, isNew, err := svc.RollbackDeployment(context.Background(), tenant, rbID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
			mu.Lock()
			defer mu.Unlock()
			errs[slot] = err
			ids[run.ID] = true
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

func rbLiveRollbacks(t *testing.T, repo *adapters.MemoryOrchestratorRepository, tenant, source string) []contracts.DeploymentRun {
	t.Helper()
	runs, err := repo.ListRuns(context.Background(), tenant)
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
	repo := adapters.NewMemoryOrchestratorRepository()
	rbSave(t, repo, rbSeed{1, "t1", rbDigest("a"), "", 1})
	rbSave(t, repo, rbSeed{2, "t1", rbDigest("b"), "", 2})
	rbSave(t, repo, rbSeed{1, "t2", rbDigest("a"), "", 1})
	rbSave(t, repo, rbSeed{2, "t2", rbDigest("b"), "", 2})
	svc := rbService2(repo)
	first, created, err := svc.RollbackDeployment(context.Background(), "t1", rbID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.True(t, created)
	again, created, err := svc.RollbackDeployment(context.Background(), "t1", rbID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.ID, again.ID)
	other, created, err := svc.RollbackDeployment(context.Background(), "t2", rbID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, first.ID, other.ID)
}
