/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE TAG ADMISSION TESTS (V.3 role 20)

 1. Role:
    - Tagged image references are admitted only in local/dev and on the internal rollback path.
 2. Invariants:
    - Real Postgres (DATABASE_URL) and real production adapters; zero inline comments below this header.
*/
package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func tagRequest(tenant, repository string) contracts.DeployRequest {
	return contracts.DeployRequest{
		TenantID: tenant, ServiceName: "orders-api", Namespace: "staging", Environment: "dev",
		ImageRepository: repository, ImageDigest: sha256Of(1),
	}
}

func TestImageTagAdmissionByServerPolicy(t *testing.T) {
	for _, tagged := range []string{"app:v1", "host:5000/app:v1"} {
		_, err := rules.NormalizeAndValidate(tagRequest("tenant-a", tagged))
		require.True(t, isValidationError(err), "%s: %v", tagged, err)
		_, err = rules.NormalizeAndValidateWith(tagRequest("tenant-a", tagged), rules.BuildPolicy{TagAllowed: true})
		require.NoError(t, err)
	}
	_, err := rules.NormalizeAndValidate(tagRequest("tenant-a", "host:5000/app"))
	require.NoError(t, err)
}

func TestImageTagAllowedOnlyOnInternalRollback(t *testing.T) {
	env := newEnv(t)
	tenant := env.tenant("tag")
	for n, repository := range []string{"registry.example/orders:v1", "registry.example/orders:v2"} {
		run := env.run(tenant, n+1, contracts.RunStatusReady, func(r *contracts.DeploymentRun) {
			r.ServiceName, r.ImageRepository, r.ImageDigest = "orders-api", repository, sha256Of(n+1)
		})
		require.NoError(t, env.repo.SaveRun(context.Background(), run))
	}
	gates := adapters.NewParallelGateRunnerAdapter(adapters.NewSecurityGateBridgeAdapter(nil), adapters.NewPolicyGateBridgeAdapter(nil), nil)
	svc := service.NewDeploymentOrchestratorService(env.repo, gates, nil, adapters.NewLiveKubernetesRolloutAdapter(nil))
	_, err := svc.StartDeployment(context.Background(), tagRequest(tenant, "registry.example/orders:v1"))
	require.True(t, isValidationError(err), "client request: %v", err)
	run, created, err := svc.RollbackDeployment(context.Background(), tenant, env.runID(2), "actor", contracts.RollbackDeploymentRequest{Reason: "bad release"})
	require.True(t, created)
	require.False(t, isValidationError(err), "rollback: %v", err)
	require.Equal(t, "registry.example/orders:v1", run.ImageRepository)
	_, isApp := sharedErrors.AsApplicationError(err)
	require.True(t, isApp, "rollback must reach the fail-closed gate: %v", err)
}

func TestImageTagAllowedForRedeployOfPlatformBuiltRun(t *testing.T) {
	env := newEnv(t)
	tenant := env.tenant("redeploy")
	built := env.run(tenant, 1, contracts.RunStatusReady, func(r *contracts.DeploymentRun) {
		r.ServiceName, r.ImageRepository, r.ImageDigest = "orders-api", "registry.example/orders:v1", sha256Of(1)
		r.BuildMode = contracts.BuildModeServer
	})
	require.NoError(t, env.repo.SaveRun(context.Background(), built))
	gates := adapters.NewParallelGateRunnerAdapter(adapters.NewSecurityGateBridgeAdapter(nil), adapters.NewPolicyGateBridgeAdapter(nil), nil)
	svc := service.NewDeploymentOrchestratorService(env.repo, gates, nil, adapters.NewLiveKubernetesRolloutAdapter(nil))
	_, err := svc.StartDeployment(context.Background(), tagRequest(tenant, "registry.example/orders:v1"))
	require.False(t, isValidationError(err), "redeploy of a built image: %v", err)
	_, err = svc.StartDeployment(context.Background(), tagRequest(tenant, "registry.example/orders:v2"))
	require.True(t, isValidationError(err), "unbuilt tag: %v", err)
}
