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
	"reflect"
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

func buildConformanceStepDeps(fakeCS *k8sfake.Clientset, repo *scopedRepo) (*stepsv1.DeploymentStepsHandler, *middleware.StepChain) {
	kubeClient := k8sclient.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig())
	rollout := adapters.NewLiveKubernetesRolloutAdapter(kubeClient)
	leases := infraorch.NewPostgresLeaseStore(repo.db, time.Minute)
	chain := middleware.NewStepChain(leases, repo)
	handler := stepsv1.NewDeploymentStepsHandler(stepsv1.StepHandlerDeps{
		Repo: repo, Durability: repo, Rollout: rollout, Lifecycle: rollout,
		Security: adapters.NewSecurityGateBridgeAdapter(func(context.Context, contracts.DeployRequest) (bool, string, error) { return true, "", nil }),
		Policy:   adapters.NewPolicyGateBridgeAdapter(func(context.Context, contracts.DeployRequest) (bool, string, error) { return true, "", nil }),
	})
	return handler, chain
}

type stepTaskSpec struct {
	tenant, instance, stepID, contract, key string
	payload                                 []byte
}

func makeStepTask(s stepTaskSpec) orchestration.StepTask {
	tenant, instance, stepID, contract, key, payload := s.tenant, s.instance, s.stepID, s.contract, s.key, s.payload
	now := time.Now().UTC()
	return orchestration.StepTask{
		ProcessID: "deployment-orchestrator.deploy-workload", ProcessVersion: "1",
		InstanceID: instance, TenantID: tenant, StepID: stepID, StepContract: contract,
		IdempotencyKey: key, FencingToken: 0, Deadline: now.Add(time.Minute),
		OnBehalfOf: orchestration.OnBehalfOfClaim{
			Actor: "workload:idp-orchestration-engine", Subject: "ci-bot", TenantID: tenant, ExpiresAt: now.Add(time.Minute),
		},
		Payload: payload,
	}
}

func TestStepConformance_ProvisionLookupCompensateAndOutcome(t *testing.T) {
	fakeCS := k8sfake.NewSimpleClientset()
	env := newEnv(t)
	tenant, instance := env.tenant("conf"), env.runID(1)
	handler, chain := buildConformanceStepDeps(fakeCS, env.repo)
	bindings := handler.StepBindings(chain)
	if len(bindings) != 9 {
		t.Fatalf("expected 9 step bindings, got %d", len(bindings))
	}
	req := contracts.DeployRequest{
		TenantID: tenant, ServiceName: "orders", Namespace: "staging", Environment: "staging",
		ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Port: 8080, Replicas: 1, Strategy: "rolling",
	}
	rawReq, _ := json.Marshal(req)
	provKey := infraorch.BuildStepKey(tenant, "deployment-orchestrator.deploy-workload", instance, "provision-workload")
	out, err := bindings[4].Handler(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "provision-workload", stepsv1.ContractProvisionWorkload, provKey, rawReq}))
	if err != nil || !out.Succeeded {
		t.Fatalf("expected provision step to succeed, out=%+v err=%v", out, err)
	}
	replay, err2 := bindings[4].Handler(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "provision-workload", stepsv1.ContractProvisionWorkload, provKey, rawReq}))
	if err2 != nil || !replay.Succeeded || !stepOutputJSONEqual(out.Output, replay.Output) {
		t.Fatalf("expected idempotent replay from step_results, first=%s replay=%s err=%v", out.Output, replay.Output, err2)
	}
	lkpOut, lkpErr := bindings[6].Handler(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "lookup-workload", stepsv1.ContractLookupWorkload, provKey + ":lookup", rawReq}))
	if lkpErr != nil || !lkpOut.Succeeded {
		t.Fatalf("expected lookup-workload to find deployed workload, got %+v err=%v", lkpOut, lkpErr)
	}
	compOut, compErr := bindings[5].Handler(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "compensate-workload", stepsv1.ContractCompensate, infraorch.BuildCompensationKey(provKey), rawReq}))
	if compErr != nil || !compOut.Succeeded {
		t.Fatalf("expected compensate-workload to delete resources, got %+v err=%v", compOut, compErr)
	}
	assertWorkloadDeleted(t, fakeCS, req)
	assertOutcomeAndOutboxSaved(t, env, bindings[8].Handler, req)
}

func stepOutputJSONEqual(a, b []byte) bool {
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return string(a) == string(b)
	}
	return reflect.DeepEqual(va, vb)
}

func assertOutcomeAndOutboxSaved(t *testing.T, env *doEnv, recordFn orchestration.StepHandlerFunc, req contracts.DeployRequest) {
	t.Helper()
	tenant, instance := req.TenantID, env.runID(1)
	run := env.run(tenant, 1, contracts.RunStatusReady, func(r *contracts.DeploymentRun) { r.ServiceName = req.ServiceName })
	if err := env.repo.SaveRun(context.Background(), run); err != nil {
		t.Fatalf("save run: %v", err)
	}
	outPayload, _ := json.Marshal(contracts.DeployWorkflowOutput{Run: run, Outcome: "completed"})
	outKey := infraorch.BuildOutcomeKey(tenant, "deployment-orchestrator.deploy-workload", instance, "completed")
	res, err := recordFn(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "record-outcome", stepsv1.ContractRecordOutcome, outKey, outPayload}))
	if err != nil || !res.Succeeded {
		t.Fatalf("expected record-outcome to succeed, res=%+v err=%v", res, err)
	}
	events, _ := env.repo.ListOutboxEvents(context.Background(), tenant)
	if len(events) != 1 || events[0].EventType != "deployment-orchestrator.deploy-workload.completed.v1" || events[0].Visibility != "internal" {
		t.Fatalf("expected 1 internal outbox event, got %+v", events)
	}
	storedStep, stepErr := env.repo.FindStepResult(context.Background(), tenant, outKey)
	if stepErr != nil || storedStep == nil || !storedStep.Succeeded {
		t.Fatalf("H-50: expected atomic step_result persisted with outcome+outbox, got %+v err=%v", storedStep, stepErr)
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
