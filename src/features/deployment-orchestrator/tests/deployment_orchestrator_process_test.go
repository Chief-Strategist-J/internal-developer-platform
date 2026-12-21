/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPORAL PROCESS TIER TESTS (O-25, O-51, O-62, O-91, H-78)

 1. Role:
    - Verifies Temporal workflow execution (happy path, unknown-outcome lookup,
    pre-pivot compensation, signal/query handling, deterministic replay), routing
    rule tables (O-51), and policy completeness matrix (O-62).
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	stepsv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/steps/v1"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	featorch "internal-developer-platform/src/features/deployment-orchestrator/internal/orchestration"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

func TestRoutingRulesAndPolicyCompleteness(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	if !rules.EvaluateIdentityGateBranch(rules.RoutingState{HasIdentityGate: true}, now) {
		t.Fatalf("expected identity gate branch enabled")
	}
	if rules.EvaluateIdentityGateBranch(rules.RoutingState{HasIdentityGate: false}, now) {
		t.Fatalf("expected identity gate branch disabled")
	}
	if !rules.EvaluatePostDeployBranch(rules.RoutingState{HasPostDeploy: true, ProvisionSucceeded: true}, now) {
		t.Fatalf("expected postdeploy branch enabled")
	}
	if rules.EvaluateCompensationBranch(rules.RoutingState{PivotReached: true}, now) {
		t.Fatalf("expected no compensation after pivot")
	}
	profile := rules.DeployWorkloadPolicyProfile()
	classes := []orchestration.FailureClass{
		orchestration.ClassRejected, orchestration.ClassInvalid, orchestration.ClassCredential,
		orchestration.ClassTransient, orchestration.ClassThrottled, orchestration.ClassConflict,
		orchestration.ClassUnknown, orchestration.ClassNotFound, orchestration.ClassDeadline,
		orchestration.ClassLost, orchestration.ClassCancelled,
	}
	for _, cls := range classes {
		if profile.Policies.Rules[cls] == "" {
			t.Fatalf("O-62: missing failure policy action for class %s", cls)
		}
	}
}

func makeWorkflowInput(runID string) []byte {
	in := contracts.DeployWorkflowInput{
		Run: contracts.DeploymentRun{
			ID: runID, TenantID: "default", ServiceName: "orders", Namespace: "staging",
			Environment: "staging", ImageRepository: "ghcr.io/org/orders",
			ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Port:        8080, Replicas: 1, Strategy: "rolling", Status: contracts.RunStatusPending,
		},
		Request: contracts.DeployRequest{
			TenantID: "default", ServiceName: "orders", Namespace: "staging",
			Environment: "staging", ImageRepository: "ghcr.io/org/orders",
			ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Port:        8080, Replicas: 1, Strategy: "rolling", Wait: true,
		},
		HasPostDeploy: true, ProcessID: rules.ProcessIDDeployWorkload,
		Actor: "workload:idp-deployment-orchestrator", Subject: "alice",
		Policy: &contracts.WorkflowActivityPolicy{
			StepDeadline: 60 * time.Second, ProcessDeadline: 10 * time.Minute,
			MaxAttempts: 3, InitialInterval: 100 * time.Millisecond, BackoffCoefficient: 2.0, RetrySleep: 10 * time.Millisecond,
		},
	}
	raw, _ := json.Marshal(in)
	return raw
}

func seedWorkflowRun(t *testing.T) string {
	t.Helper()
	e := newEnv(t)
	id := e.runID(1)
	now := time.Now().UTC()
	run := contracts.DeploymentRun{
		ID: id, TenantID: "default", ServiceName: "orders", Namespace: "staging", Environment: "staging",
		ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Port: 8080, Replicas: 1, Strategy: "rolling", Status: contracts.RunStatusPending, BuildMode: contracts.BuildModeLocal, CreatedAt: now, UpdatedAt: now,
	}
	if err := e.repo.SaveRun(context.Background(), run); err != nil {
		t.Fatalf("seed workflow run: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.db.Exec(`UPDATE deployment_orchestrator.deployment_runs SET status = 'FAILED', failure_reason = 'test cleanup' WHERE tenant_id = 'default' AND id = $1 AND status = 'PENDING'`, id)
	})
	return id
}

func registerAllTestActivities(env *testsuite.TestWorkflowEnvironment, handler *stepsv1.DeploymentStepsHandler, chain *middleware.StepChain) {
	for _, sb := range handler.StepBindings(chain) {
		env.RegisterActivityWithOptions(sb.Handler, activity.RegisterOptions{Name: sb.Contract})
	}
}

func TestDeployWorkloadProcess_TemporalHappyAndQuery(t *testing.T) {
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	registerAllTestActivities(env, handler, chain)
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, makeWorkflowInput(seedWorkflowRun(t)))
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	var rawOut []byte
	if err := env.GetWorkflowResult(&rawOut); err != nil {
		t.Fatalf("get workflow result: %v", err)
	}
	var out contracts.DeployWorkflowOutput
	if err := json.Unmarshal(rawOut, &out); err != nil || out.Outcome != "completed" || out.Run.Status != contracts.RunStatusReady {
		t.Fatalf("expected completed READY output, got %+v err=%v", out, err)
	}
	qVal, qErr := env.QueryWorkflow("status")
	if qErr != nil {
		t.Fatalf("query status failed: %v", qErr)
	}
	var status orchestration.InstanceStatus
	if err := qVal.Get(&status); err != nil || !status.PivotReached || status.State != orchestration.StateCompleted {
		t.Fatalf("unexpected queried status: %+v err=%v", status, err)
	}
}

func TestDeployWorkloadProcess_UnknownLookupAndCompensation(t *testing.T) {
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	registerAllTestActivities(env, handler, chain)
	env.OnActivity(stepsv1.ContractProvisionWorkload, mock.Anything, mock.Anything).Return(orchestration.StepOutcome{
		Succeeded: false, Class: orchestration.ClassUnknown, Reason: "timeout after send",
	}, nil).Once()
	env.OnActivity(stepsv1.ContractLookupWorkload, mock.Anything, mock.Anything).Return(orchestration.StepOutcome{
		Succeeded: true, Output: []byte(`{"endpoint_url":"http://orders.staging.svc.cluster.local:8080"}`),
	}, nil).Once()
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, makeWorkflowInput(seedWorkflowRun(t)))
	var rawOut []byte
	_ = env.GetWorkflowResult(&rawOut)
	var out contracts.DeployWorkflowOutput
	_ = json.Unmarshal(rawOut, &out)
	if out.Outcome != "completed" || out.Run.EndpointURL == "" {
		t.Fatalf("expected lookup-workload to recover unknown outcome, got %+v", out)
	}
	assertCompensationOnExhaustedFailure(t)
}

func assertCompensationOnExhaustedFailure(t *testing.T) {
	t.Helper()
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	registerAllTestActivities(env, handler, chain)
	env.OnActivity(stepsv1.ContractProvisionWorkload, mock.Anything, mock.Anything).Return(orchestration.StepOutcome{
		Succeeded: false, Class: orchestration.ClassTransient, AttemptsExhausted: true, Reason: "k8s down",
	}, nil).Times(2)
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, makeWorkflowInput(seedWorkflowRun(t)))
	var rawOut []byte
	_ = env.GetWorkflowResult(&rawOut)
	var out contracts.DeployWorkflowOutput
	_ = json.Unmarshal(rawOut, &out)
	if out.Outcome != "compensated" || out.Run.Status != contracts.RunStatusFailed {
		t.Fatalf("expected compensated FAILED output, got %+v", out)
	}
	env.AssertExpectations(t)
}

func TestDeployWorkloadProcess_CancelSignalBeforePivot(t *testing.T) {
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	handler, chain := buildConformanceStepDeps(k8sfake.NewSimpleClientset(), newEnv(t).repo)
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	registerAllTestActivities(env, handler, chain)
	env.RegisterDelayedCallback(func() { env.SignalWorkflow("cancel", "operator abort") }, 0)
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, makeWorkflowInput(seedWorkflowRun(t)))
	var rawOut []byte
	_ = env.GetWorkflowResult(&rawOut)
	var out contracts.DeployWorkflowOutput
	_ = json.Unmarshal(rawOut, &out)
	if out.Outcome != "cancelled" || out.Run.FailureReason != "operator abort" {
		t.Fatalf("expected cancelled outcome with reason, got %+v", out)
	}
}

func TestDeployWorkloadProcess_DeterministicReplay(t *testing.T) {
	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	dc := converter.GetDefaultDataConverter()
	inPayloads, _ := dc.ToPayloads(makeWorkflowInput("drun_replay01"))
	hist := &historypb.History{Events: []*historypb.HistoryEvent{
		{EventId: 1, EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_STARTED, Attributes: &historypb.HistoryEvent_WorkflowExecutionStartedEventAttributes{
			WorkflowExecutionStartedEventAttributes: &historypb.WorkflowExecutionStartedEventAttributes{
				WorkflowType: &commonpb.WorkflowType{Name: featorch.WorkflowNameDeployWorkload},
				TaskQueue:    &taskqueuepb.TaskQueue{Name: "idp-orchestration-critical"},
				Input:        inPayloads,
			},
		}},
		{EventId: 2, EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_SCHEDULED, Attributes: &historypb.HistoryEvent_WorkflowTaskScheduledEventAttributes{
			WorkflowTaskScheduledEventAttributes: &historypb.WorkflowTaskScheduledEventAttributes{},
		}},
		{EventId: 3, EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_STARTED, Attributes: &historypb.HistoryEvent_WorkflowTaskStartedEventAttributes{
			WorkflowTaskStartedEventAttributes: &historypb.WorkflowTaskStartedEventAttributes{ScheduledEventId: 2},
		}},
	}}
	if err := replayer.ReplayWorkflowHistory(nil, hist); err != nil {
		t.Fatalf("O-91 deterministic replay failed: %v", err)
	}
}

type testTemporalProcessEngine struct {
	steps []orchestration.StepBinding
}

func (e *testTemporalProcessEngine) bindSteps(steps []orchestration.StepBinding) {
	e.steps = steps
}

func (e *testTemporalProcessEngine) Start(ctx context.Context, req orchestration.StartProcessRequest) (orchestration.InstanceRef, error) {
	return e.ExecuteAndAwait(ctx, req, nil)
}

func (e *testTemporalProcessEngine) ExecuteAndAwait(_ context.Context, req orchestration.StartProcessRequest, out any) (orchestration.InstanceRef, error) {
	if strings.Contains(req.BusinessKey, ":") {
		return orchestration.InstanceRef{}, fmt.Errorf("H-81 violation: BusinessKey must not contain ':' (%s)", req.BusinessKey)
	}
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: req.TenantID + ":" + req.ProcessID + ":" + req.BusinessKey})
	env.RegisterWorkflowWithOptions(featorch.DeployWorkloadProcess, workflow.RegisterOptions{Name: featorch.WorkflowNameDeployWorkload})
	for _, sb := range e.steps {
		env.RegisterActivityWithOptions(sb.Handler, activity.RegisterOptions{Name: sb.Contract})
	}
	env.ExecuteWorkflow(featorch.WorkflowNameDeployWorkload, req.Input)
	if err := env.GetWorkflowError(); err != nil {
		return orchestration.InstanceRef{}, err
	}
	if out != nil && env.IsWorkflowCompleted() {
		_ = env.GetWorkflowResult(out)
	}
	return orchestration.InstanceRef{ProcessID: req.ProcessID, InstanceID: req.BusinessKey, RunID: uuid.NewString(), TenantID: req.TenantID, Version: "1"}, nil
}

func (e *testTemporalProcessEngine) Signal(_ context.Context, _ orchestration.SignalProcessRequest) error {
	return nil
}

func (e *testTemporalProcessEngine) Query(_ context.Context, _ orchestration.QueryProcessRequest) (orchestration.InstanceStatus, error) {
	return orchestration.InstanceStatus{}, nil
}

func (e *testTemporalProcessEngine) Cancel(_ context.Context, _ orchestration.InstanceRef, _ string) error {
	return nil
}

func (e *testTemporalProcessEngine) Pause(_ context.Context, _ orchestration.InstanceRef, _ string) error {
	return nil
}

func (e *testTemporalProcessEngine) Resume(_ context.Context, _ orchestration.InstanceRef) error {
	return nil
}
