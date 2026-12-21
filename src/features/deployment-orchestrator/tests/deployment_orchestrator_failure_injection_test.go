/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR FAILURE INJECTION TESTS (H-40, H-50, H-53, H-62, H-78)

 1. Role:
    - Injects failures across M-04 step chain, retryable step outcomes (proving step_results
    is not poisoned on transient/unknown), outcome step failures (proving state remains
    completing), and post-pivot non-compensation invariants.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	stepsv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/steps/v1"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	featorch "internal-developer-platform/src/features/deployment-orchestrator/internal/orchestration"
	"internal-developer-platform/src/infra/middleware"
	infraorch "internal-developer-platform/src/infra/orchestration"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type faultRolloutPort struct {
	calls int
	errs  []error
}

func (f *faultRolloutPort) ProvisionAndDeploy(_ context.Context, req contracts.DeployRequest) (string, error) {
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return "", f.errs[idx]
	}
	return "http://" + req.ServiceName + "." + req.Namespace + ".svc.cluster.local:8080", nil
}

func TestFailureInjection_RetryableFailuresDoNotPoisonStepResults(t *testing.T) {
	env := newEnv(t)
	tenant, instance, repo := env.tenant("fi1"), env.runID(1), env.repo
	faultRollout := &faultRolloutPort{
		errs: []error{
			&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "k8s api 503", Retryable: true, AttemptsExhausted: true},
			nil,
		},
	}
	chain := middleware.NewStepChain(infraorch.NewPostgresLeaseStore(repo.db, time.Minute), repo)
	handler := stepsv1.NewDeploymentStepsHandler(stepsv1.StepHandlerDeps{Repo: repo, Durability: repo, Rollout: faultRollout})
	prov := handler.StepBindings(chain)[4].Handler
	rawReq, _ := json.Marshal(contracts.DeployRequest{
		TenantID: tenant, ServiceName: "orders", Namespace: "staging", Environment: "staging",
		ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Port: 8080, Replicas: 1, Strategy: "rolling",
	})
	key := infraorch.BuildStepKey(tenant, rules.ProcessIDDeployWorkload, instance, "provision-workload")
	firstOut, firstErr := prov(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "provision-workload", stepsv1.ContractProvisionWorkload, key, rawReq}))
	if firstErr != nil || firstOut.Succeeded || firstOut.Class != orchestration.ClassTransient || !firstOut.AttemptsExhausted {
		t.Fatalf("expected transient exhausted failure, got %+v err=%v", firstOut, firstErr)
	}
	secondOut, secondErr := prov(context.Background(), makeStepTask(stepTaskSpec{tenant, instance, "provision-workload", stepsv1.ContractProvisionWorkload, key, rawReq}))
	if secondErr != nil || !secondOut.Succeeded || faultRollout.calls != 2 {
		t.Fatalf("expected retry with same key to re-execute and succeed, got %+v calls=%d err=%v", secondOut, faultRollout.calls, secondErr)
	}
}

func TestFailureInjection_RecordOutcomeFailureKeepsCompletingState(t *testing.T) {
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	registerAllTestActivities(env, handler, chain)
	env.OnActivity(stepsv1.ContractRecordOutcome, mock.Anything, mock.Anything).Return(orchestration.StepOutcome{
		Succeeded: false, Class: orchestration.ClassTransient, Reason: "postgres unavailable",
	}, nil).Times(2)
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, makeWorkflowInput("drun_fi_outcome"))
	if env.GetWorkflowError() == nil {
		t.Fatalf("expected workflow error when record-outcome fails persistently")
	}
	qVal, qErr := env.QueryWorkflow("status")
	if qErr != nil {
		t.Fatalf("query status failed: %v", qErr)
	}
	var st orchestration.InstanceStatus
	if err := qVal.Get(&st); err != nil || st.State != orchestration.StateCompleting {
		t.Fatalf("H-50: expected state to remain completing when record-outcome fails, got %+v err=%v", st, err)
	}
	env.AssertExpectations(t)
}

func TestFailureInjection_M04EnforcesAuthDeadlineAndFencingOnSteps(t *testing.T) {
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	prov := handler.StepBindings(chain)[4].Handler
	now := time.Now().UTC()
	task := makeStepTask(stepTaskSpec{"default", "1", "provision-workload", stepsv1.ContractProvisionWorkload, "default:p:1:provision-workload", []byte(`{}`)})
	task.Deadline = now.Add(-time.Second)
	dlOut, _ := prov(context.Background(), task)
	if dlOut.Class != orchestration.ClassDeadline {
		t.Fatalf("expected ClassDeadline, got %+v", dlOut)
	}
	task.Deadline = now.Add(time.Minute)
	task.OnBehalfOf.Actor = "evil-caller"
	authOut, _ := prov(context.Background(), task)
	if authOut.Class != orchestration.ClassCredential {
		t.Fatalf("expected ClassCredential for untrusted actor, got %+v", authOut)
	}
	unkOut, err := handler.StepBindings(chain)[4].Handler(context.Background(), makeStepTask(stepTaskSpec{"default", "1", "provision-workload", "unknown.step@v9", "k", []byte(`{}`)}))
	if err != nil || unkOut.Succeeded || unkOut.Class != orchestration.ClassInvalid {
		t.Fatalf("expected M-04 to return unsuccessful ClassInvalid StepOutcome, out=%+v err=%v", unkOut, err)
	}
}

func TestFailureInjection_NilKubernetesFailsClosedAndPostPivotNoComp(t *testing.T) {
	repo := newEnv(t).repo
	chain := middleware.NewStepChain(infraorch.NewPostgresLeaseStore(repo.db, time.Minute), repo)
	handler := stepsv1.NewDeploymentStepsHandler(stepsv1.StepHandlerDeps{Repo: repo, Durability: repo})
	prov := handler.StepBindings(chain)[4].Handler
	rawReq, _ := json.Marshal(contracts.DeployRequest{TenantID: "default", ServiceName: "orders", Namespace: "staging", Environment: "staging", ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Port: 8080, Replicas: 1})
	out, err := prov(context.Background(), makeStepTask(stepTaskSpec{"default", "drun_nil", "provision-workload", stepsv1.ContractProvisionWorkload, "k_nil", rawReq}))
	if err != nil || out.Succeeded || out.Class != orchestration.ClassTransient || !out.AttemptsExhausted {
		t.Fatalf("expected fail-closed ClassTransient on nil rollout, got %+v err=%v", out, err)
	}
	if rules.EvaluateCompensationBranch(rules.RoutingState{PivotReached: true, Cancelled: true}, time.Unix(1700000000, 0)) {
		t.Fatalf("O-66: compensation must never run once pivot is reached")
	}
}
