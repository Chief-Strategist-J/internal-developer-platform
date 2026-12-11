/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STEP CONFORMANCE TESTS (O-25, H-50, H-53, H-78)

 1. Role:
    - Verifies step handlers against step contracts: M-04 chain wrapping, step_results
    idempotent replay, lookup/compensation steps, and atomic outcome + outbox writes.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	stepsv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/steps/v1"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	infraorch "internal-developer-platform/src/infra/orchestration"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

func buildConformanceStepDeps(fakeCS *k8sfake.Clientset) (*adapters.MemoryOrchestratorRepository, *stepsv1.DeploymentStepsHandler, *middleware.StepChain) {
	repo := adapters.NewMemoryOrchestratorRepository()
	kubeClient := k8sclient.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig())
	rollout := adapters.NewLiveKubernetesRolloutAdapter(kubeClient)
	leases := infraorch.NewLeaseManager()
	chain := middleware.NewStepChain(leases, repo)
	handler := stepsv1.NewDeploymentStepsHandler(stepsv1.StepHandlerDeps{
		Repo: repo, Durability: repo, Rollout: rollout, Lifecycle: rollout,
		Security: adapters.NewSecurityGateBridgeAdapter(func(context.Context, contracts.DeployRequest) (bool, string, error) { return true, "", nil }),
		Policy:   adapters.NewPolicyGateBridgeAdapter(func(context.Context, contracts.DeployRequest) (bool, string, error) { return true, "", nil }),
	})
	return repo, handler, chain
}

func makeStepTask(stepID, contract, key string, payload []byte) orchestration.StepTask {
	now := time.Now().UTC()
	return orchestration.StepTask{
		ProcessID: "deployment-orchestrator.deploy-workload", ProcessVersion: "1",
		InstanceID: "drun_conf1", TenantID: "default", StepID: stepID, StepContract: contract,
		IdempotencyKey: key, FencingToken: 1, Deadline: now.Add(time.Minute),
		OnBehalfOf: orchestration.OnBehalfOfClaim{
			Actor: "workload:idp-orchestration-engine", Subject: "ci-bot", TenantID: "default", ExpiresAt: now.Add(time.Minute),
		},
		Payload: payload,
	}
}

func TestStepConformance_ProvisionLookupCompensateAndOutcome(t *testing.T) {
	fakeCS := k8sfake.NewSimpleClientset()
	repo, handler, chain := buildConformanceStepDeps(fakeCS)
	bindings := handler.StepBindings(chain)
	if len(bindings) != 9 {
		t.Fatalf("expected 9 step bindings, got %d", len(bindings))
	}
	req := contracts.DeployRequest{
		TenantID: "default", ServiceName: "orders", Namespace: "staging", Environment: "staging",
		ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Port: 8080, Replicas: 1, Strategy: "rolling",
	}
	rawReq, _ := json.Marshal(req)
	provKey := infraorch.BuildStepKey("default", "deployment-orchestrator.deploy-workload", "drun_conf1", "provision-workload")
	out, err := bindings[4].Handler(context.Background(), makeStepTask("provision-workload", stepsv1.ContractProvisionWorkload, provKey, rawReq))
	if err != nil || !out.Succeeded {
		t.Fatalf("expected provision step to succeed, out=%+v err=%v", out, err)
	}
	replay, err2 := bindings[4].Handler(context.Background(), makeStepTask("provision-workload", stepsv1.ContractProvisionWorkload, provKey, rawReq))
	if err2 != nil || !replay.Succeeded || string(replay.Output) != string(out.Output) {
		t.Fatalf("expected idempotent replay from step_results, got %+v", replay)
	}
	lkpOut, lkpErr := bindings[6].Handler(context.Background(), makeStepTask("lookup-workload", stepsv1.ContractLookupWorkload, provKey+":lookup", rawReq))
	if lkpErr != nil || !lkpOut.Succeeded {
		t.Fatalf("expected lookup-workload to find deployed workload, got %+v err=%v", lkpOut, lkpErr)
	}
	compOut, compErr := bindings[5].Handler(context.Background(), makeStepTask("compensate-workload", stepsv1.ContractCompensate, infraorch.BuildCompensationKey(provKey), rawReq))
	if compErr != nil || !compOut.Succeeded {
		t.Fatalf("expected compensate-workload to delete resources, got %+v err=%v", compOut, compErr)
	}
	assertWorkloadDeleted(t, fakeCS, req)
	assertOutcomeAndOutboxSaved(t, repo, bindings[8].Handler, req)
}

func assertOutcomeAndOutboxSaved(t *testing.T, repo *adapters.MemoryOrchestratorRepository, recordFn orchestration.StepHandlerFunc, req contracts.DeployRequest) {
	t.Helper()
	run := contracts.DeploymentRun{ID: "drun_conf1", TenantID: "default", ServiceName: req.ServiceName, Status: contracts.RunStatusReady}
	_ = repo.SaveRun(context.Background(), run)
	outPayload, _ := json.Marshal(contracts.DeployWorkflowOutput{Run: run, Outcome: "completed"})
	outKey := infraorch.BuildOutcomeKey("default", "deployment-orchestrator.deploy-workload", "drun_conf1", "completed")
	res, err := recordFn(context.Background(), makeStepTask("record-outcome", stepsv1.ContractRecordOutcome, outKey, outPayload))
	if err != nil || !res.Succeeded {
		t.Fatalf("expected record-outcome to succeed, res=%+v err=%v", res, err)
	}
	events, _ := repo.ListOutboxEvents(context.Background(), "default")
	if len(events) != 1 || events[0].EventType != "deployment-orchestrator.deploy-workload.completed.v1" || events[0].Visibility != "internal" {
		t.Fatalf("expected 1 internal outbox event, got %+v", events)
	}
}

func assertWorkloadDeleted(t *testing.T, fakeCS *k8sfake.Clientset, req contracts.DeployRequest) {
	t.Helper()
	if _, getErr := fakeCS.AppsV1().Deployments(req.Namespace).Get(context.Background(), req.ServiceName, metav1.GetOptions{}); !k8serrors.IsNotFound(getErr) {
		t.Fatalf("expected deployment deleted by compensation, err=%v", getErr)
	}
	if _, getErr := fakeCS.CoreV1().Services(req.Namespace).Get(context.Background(), req.ServiceName, metav1.GetOptions{}); !k8serrors.IsNotFound(getErr) {
		t.Fatalf("expected service deleted by compensation, err=%v", getErr)
	}
}
