/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOY-WORKLOAD TEMPORAL PROCESS (V.3 role 20, H-22, H-50, H-75)

 1. Role:
    - Defines the durable Temporal workflow for deployment-orchestrator.deploy-workload@v1:
    parallel pre-deploy gates -> pivot workload provisioning (with unknown lookup &
    pre-pivot compensation) -> post-deploy governance -> transactional record-outcome.
 2. Invariants:
    - Uses workflow.Now, workflow.Go, workflow.NewWaitGroup, workflow.ExecuteActivity,
    workflow.GetSignalChannel, workflow.SetQueryHandler, and workflow.GetVersion only.
    - Never writes outbox directly (H-50); every function <= 30 non-blank lines, <= 5 params.
    - Zero inline comments below this header.
*/
package orchestration

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
)

const (
	WorkflowNameDeployWorkload = "deployment-orchestrator.deploy-workload"
	stepContractVerifyIdentity = "deployment-orchestrator.verify-identity@v1"
	stepContractAssessImage    = "deployment-orchestrator.assess-image@v1"
	stepContractCheckPolicy    = "deployment-orchestrator.check-policy@v1"
	stepContractPreDeploy      = "deployment-orchestrator.evaluate-predeploy@v1"
	stepContractProvision      = "deployment-orchestrator.provision-workload@v1"
	stepContractCompensate     = "deployment-orchestrator.compensate-workload@v1"
	stepContractLookup         = "deployment-orchestrator.lookup-workload@v1"
	stepContractPostDeploy     = "deployment-orchestrator.evaluate-postdeploy@v1"
	stepContractRecordOutcome  = "deployment-orchestrator.record-outcome@v1"

	signalCancel = "cancel"
	signalPause  = "pause"
	signalResume = "resume"
)

var controlSignalNames = []string{signalCancel, signalPause, signalResume}

type ActivityPolicy = contracts.WorkflowActivityPolicy

func mergeActivityPolicy(base ActivityPolicy, override *contracts.WorkflowActivityPolicy) (ActivityPolicy, error) {
	if override != nil {
		if base.StepDeadline <= 0 {
			base.StepDeadline = override.StepDeadline
		}
		if base.ProcessDeadline <= 0 {
			base.ProcessDeadline = override.ProcessDeadline
		}
		if base.MaxAttempts <= 0 {
			base.MaxAttempts = override.MaxAttempts
		}
		if base.InitialInterval <= 0 {
			base.InitialInterval = override.InitialInterval
		}
		if base.BackoffCoefficient <= 0 {
			base.BackoffCoefficient = override.BackoffCoefficient
		}
		if base.RetrySleep <= 0 {
			base.RetrySleep = override.RetrySleep
		}
	}
	if base.StepDeadline <= 0 || base.ProcessDeadline <= 0 || base.MaxAttempts <= 0 {
		return ActivityPolicy{}, fmt.Errorf("activity policy deadlines and max attempts must be configured")
	}
	return base, nil
}

type controlPayload struct {
	SignalID string `json:"signal_id"`
	Reason   string `json:"reason"`
	Seq      int64  `json:"seq"`
}

type controlCommand struct {
	name string
	controlPayload
}

type processState struct {
	input         contracts.DeployWorkflowInput
	status        kernelorch.InstanceStatus
	cancelled     bool
	paused        bool
	cancelReason  string
	provisioned   bool
	dispatched    bool
	noChange      bool
	activityInput []byte
	policy        ActivityPolicy
	seenSignals   map[string]bool
}

type preDeployGateResults struct {
	idOut  kernelorch.StepOutcome
	secOut kernelorch.StepOutcome
	polOut kernelorch.StepOutcome
	ecoOut kernelorch.StepOutcome
	idErr  error
	secErr error
	polErr error
	ecoErr error
}

func DeployWorkloadProcessBinding(taskQueue string, policies ...ActivityPolicy) kernelorch.ProcessBinding {
	var policy ActivityPolicy
	if len(policies) > 0 {
		policy = policies[0]
	}
	return kernelorch.ProcessBinding{
		ProcessID:    rules.ProcessIDDeployWorkload,
		Version:      "1",
		WorkflowName: WorkflowNameDeployWorkload,
		TaskQueue:    taskQueue,
		WorkflowFn: func(ctx workflow.Context, rawInput []byte) ([]byte, error) {
			return runDeployWorkload(ctx, rawInput, policy)
		},
		Definition: deployWorkloadProcessDefinition(policy),
	}
}

func DeployWorkloadProcessDefinition(policies ...ActivityPolicy) kernelorch.Process {
	var policy ActivityPolicy
	if len(policies) > 0 {
		policy = policies[0]
	}
	return deployWorkloadProcessDefinition(policy)
}

func deployWorkloadProcessDefinition(policy ActivityPolicy) kernelorch.Process {
	return kernelorch.Process{
		ID:                  rules.ProcessIDDeployWorkload,
		Version:             "1",
		Owner:               "deployment-orchestrator",
		BusinessKeyTemplate: "<id>",
		PivotStepID:         "provision-workload",
		Defaults: kernelorch.ProcessDefaults{
			PolicyProfile: "platform-default@v1",
			Priority:      kernelorch.PriorityCritical,
			Deadline:      policy.ProcessDeadline,
		},
		Stages: buildDeployWorkloadStages(),
	}
}

func buildDeployWorkloadStages() []kernelorch.Stage {
	return []kernelorch.Stage{
		{ID: "predeploy-gates", CompensationScope: false, Overlap: false},
		{ID: "provision-and-rollout", CompensationScope: true, Overlap: false},
		{ID: "postdeploy-governance", CompensationScope: false, Overlap: false},
		{ID: "outcome", CompensationScope: false, Overlap: false},
	}
}

func DeployWorkloadProcess(ctx workflow.Context, rawInput []byte) ([]byte, error) {
	return runDeployWorkload(ctx, rawInput, ActivityPolicy{})
}

func prepareProcessState(ctx workflow.Context, rawInput []byte, policy ActivityPolicy) (*processState, error) {
	var in contracts.DeployWorkflowInput
	if err := json.Unmarshal(rawInput, &in); err != nil {
		return nil, err
	}
	resolved, err := mergeActivityPolicy(policy, in.Policy)
	if err != nil {
		return nil, err
	}
	_ = workflow.GetVersion(ctx, "deploy-workload-v1", workflow.DefaultVersion, 1)
	st := initProcessState(ctx, in, rawInput)
	st.policy = resolved
	registerWorkflowHandlers(ctx, st)
	return st, nil
}

func runDeployWorkload(ctx workflow.Context, rawInput []byte, policy ActivityPolicy) ([]byte, error) {
	st, err := prepareProcessState(ctx, rawInput, policy)
	if err != nil {
		return nil, err
	}
	if waitIfPausedOrCancelled(ctx, st) {
		return finalizeCancelled(ctx, st)
	}
	if out, done := runPreDeployStage(ctx, st); done {
		return finalizeProcessOutcome(ctx, st, out)
	}
	if waitIfPausedOrCancelled(ctx, st) {
		return finalizeCancelled(ctx, st)
	}
	if out, done := runProvisionPivotStage(ctx, st); done {
		return finalizeProcessOutcome(ctx, st, out)
	}
	if waitIfPausedOrCancelled(ctx, st) {
		return finalizeCancelled(ctx, st)
	}
	if out, done := runPostDeployStage(ctx, st); done {
		return finalizeProcessOutcome(ctx, st, out)
	}
	return finalizeCompleted(ctx, st)
}

func initProcessState(ctx workflow.Context, in contracts.DeployWorkflowInput, raw []byte) *processState {
	now := workflow.Now(ctx)
	info := workflow.GetInfo(ctx)
	return &processState{
		input:         in,
		activityInput: raw,
		seenSignals:   map[string]bool{},
		status: kernelorch.InstanceStatus{
			InstanceID:   info.WorkflowExecution.ID,
			RunID:        in.Run.ID,
			ProcessID:    rules.ProcessIDDeployWorkload,
			Version:      "1",
			TenantID:     in.Run.TenantID,
			State:        kernelorch.StateRunning,
			CurrentStage: "predeploy-gates",
			StartedAt:    now,
			UpdatedAt:    now,
		},
	}
}

func registerWorkflowHandlers(ctx workflow.Context, st *processState) {
	_ = workflow.SetQueryHandler(ctx, "status", func() (kernelorch.InstanceStatus, error) {
		return st.status, nil
	})
}

func drainControlSignals(ctx workflow.Context, st *processState) {
	var cmds []controlCommand
	for _, name := range controlSignalNames {
		ch := workflow.GetSignalChannel(ctx, name)
		for {
			var raw interface{}
			if !ch.ReceiveAsync(&raw) {
				break
			}
			cmds = append(cmds, controlCommand{name: name, controlPayload: decodeControlPayload(raw)})
		}
	}
	sort.SliceStable(cmds, func(i, j int) bool { return cmds[i].Seq < cmds[j].Seq })
	for _, cmd := range cmds {
		applyControlCommand(st, cmd)
	}
}

func decodeControlPayload(raw interface{}) controlPayload {
	var p controlPayload
	switch v := raw.(type) {
	case string:
		p.Reason = v
	case map[string]interface{}:
		if b, err := json.Marshal(v); err == nil {
			_ = json.Unmarshal(b, &p)
		}
	}
	return p
}

func applyControlCommand(st *processState, cmd controlCommand) {
	if cmd.SignalID != "" {
		key := cmd.name + ":" + cmd.SignalID
		if st.seenSignals[key] {
			return
		}
		st.seenSignals[key] = true
	}
	switch cmd.name {
	case signalCancel:
		st.cancelled = true
		st.cancelReason = cmd.Reason
	case signalPause:
		st.paused = true
		st.status.State = kernelorch.StatePaused
	case signalResume:
		st.paused = false
		st.status.State = kernelorch.StateRunning
	}
}

func waitIfPausedOrCancelled(ctx workflow.Context, st *processState) bool {
	drainControlSignals(ctx, st)
	if st.paused && !st.cancelled {
		_ = workflow.Await(ctx, func() bool {
			drainControlSignals(ctx, st)
			return !st.paused || st.cancelled
		})
	}
	return st.cancelled
}

func stepDeadlineFor(ctx workflow.Context, st *processState) time.Duration {
	if st == nil {
		return time.Second
	}
	declared := st.policy.StepDeadline
	if st.status.StartedAt.IsZero() {
		return declared
	}
	rem := st.status.StartedAt.Add(st.policy.ProcessDeadline).Sub(workflow.Now(ctx))
	if rem <= time.Second {
		return time.Second
	}
	if rem < declared {
		return rem
	}
	return declared
}

func stepActivityContext(ctx workflow.Context, st *processState) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: stepDeadlineFor(ctx, st),
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts:    st.policy.MaxAttempts,
			InitialInterval:    st.policy.InitialInterval,
			BackoffCoefficient: st.policy.BackoffCoefficient,
		},
	})
}

func buildStepTask(ctx workflow.Context, st *processState, stepID, contract string, payload []byte) kernelorch.StepTask {
	now := workflow.Now(ctx)
	runID := st.input.Run.ID
	tenant := st.input.Run.TenantID
	key := tenant + ":" + rules.ProcessIDDeployWorkload + ":" + runID + ":" + stepID
	dl := now.Add(stepDeadlineFor(ctx, st))
	return kernelorch.StepTask{
		ProcessID:      rules.ProcessIDDeployWorkload,
		ProcessVersion: "1",
		InstanceID:     runID,
		TenantID:       tenant,
		StepID:         stepID,
		StepContract:   contract,
		IdempotencyKey: key,
		FencingToken:   0,
		Deadline:       dl,
		OnBehalfOf: kernelorch.OnBehalfOfClaim{
			Actor:     "workload:idp-orchestration-engine",
			Subject:   fallbackSubject(st.input.Subject),
			TenantID:  tenant,
			Audience:  "deployment-orchestrator",
			StepKey:   key,
			ExpiresAt: dl,
		},
		Payload: payload,
	}
}

func fallbackSubject(sub string) string {
	if sub == "" {
		return "workload:idp-deployment-orchestrator"
	}
	return sub
}

func runPreDeployStage(ctx workflow.Context, st *processState) (contracts.DeployWorkflowOutput, bool) {
	_ = machines.Transition(&st.input.Run, contracts.RunStatusCheckingGates)
	res := executePreDeployParallel(ctx, st)
	appendPreDeployStages(st, res)
	if out, bad := evaluatePreDeployOutcome(st, res); bad {
		return out, true
	}
	st.status.StagesCompleted = append(st.status.StagesCompleted, "predeploy-gates")
	return contracts.DeployWorkflowOutput{}, false
}

func executePreDeployParallel(ctx workflow.Context, st *processState) preDeployGateResults {
	var res preDeployGateResults
	actCtx := stepActivityContext(ctx, st)
	wg := workflow.NewWaitGroup(ctx)
	rState := rules.RoutingState{HasIdentityGate: st.input.HasIdentityGate}
	if rules.EvaluateIdentityGateBranch(rState, workflow.Now(ctx)) {
		launchStep(ctx, wg, func(gCtx workflow.Context) {
			res.idErr = workflow.ExecuteActivity(actCtx, stepContractVerifyIdentity, buildStepTask(gCtx, st, "verify-identity", stepContractVerifyIdentity, st.activityInput)).Get(gCtx, &res.idOut)
		})
	}
	launchStep(ctx, wg, func(gCtx workflow.Context) {
		res.secErr = workflow.ExecuteActivity(actCtx, stepContractAssessImage, buildStepTask(gCtx, st, "assess-image", stepContractAssessImage, st.activityInput)).Get(gCtx, &res.secOut)
	})
	launchStep(ctx, wg, func(gCtx workflow.Context) {
		res.polErr = workflow.ExecuteActivity(actCtx, stepContractCheckPolicy, buildStepTask(gCtx, st, "check-policy", stepContractCheckPolicy, st.activityInput)).Get(gCtx, &res.polOut)
	})
	launchStep(ctx, wg, func(gCtx workflow.Context) {
		res.ecoErr = workflow.ExecuteActivity(actCtx, stepContractPreDeploy, buildStepTask(gCtx, st, "evaluate-predeploy", stepContractPreDeploy, st.activityInput)).Get(gCtx, &res.ecoOut)
	})
	wg.Wait(ctx)
	return res
}

func launchStep(ctx workflow.Context, wg workflow.WaitGroup, fn func(workflow.Context)) {
	wg.Add(1)
	workflow.Go(ctx, func(gCtx workflow.Context) {
		defer wg.Done()
		fn(gCtx)
	})
}

func appendPreDeployStages(st *processState, res preDeployGateResults) {
	if st.input.HasIdentityGate {
		appendDecodedStage(st, res.idOut.Output)
	}
	appendDecodedStage(st, res.secOut.Output)
	appendDecodedStage(st, res.polOut.Output)
	appendDecodedStages(st, res.ecoOut.Output)
}

func appendDecodedStage(st *processState, raw []byte) {
	if len(raw) == 0 {
		return
	}
	var stage contracts.StageResult
	if json.Unmarshal(raw, &stage) == nil && stage.Stage != "" {
		st.input.Run.Stages = append(st.input.Run.Stages, stage)
	}
}

func appendDecodedStages(st *processState, raw []byte) {
	if len(raw) == 0 {
		return
	}
	var stages []contracts.StageResult
	if json.Unmarshal(raw, &stages) == nil && len(stages) > 0 {
		st.input.Run.Stages = append(st.input.Run.Stages, stages...)
	}
}

func evaluatePreDeployOutcome(st *processState, res preDeployGateResults) (contracts.DeployWorkflowOutput, bool) {
	outcomes := []struct {
		out kernelorch.StepOutcome
		err error
	}{
		{res.idOut, res.idErr},
		{res.secOut, res.secErr},
		{res.polOut, res.polErr},
		{res.ecoOut, res.ecoErr},
	}
	for _, item := range outcomes {
		if item.err != nil {
			return failWorkflowOutput(st, contracts.RunStatusFailed, "failed", "unavailable", item.err.Error()), true
		}
		if !item.out.Succeeded && item.out.Class != "" && item.out.Class != kernelorch.ClassRejected {
			return failWorkflowOutput(st, contracts.RunStatusFailed, "failed", string(item.out.Class), item.out.Reason), true
		}
	}
	for _, item := range outcomes {
		if !item.out.Succeeded && item.out.Class == kernelorch.ClassRejected {
			return failWorkflowOutput(st, contracts.RunStatusBlocked, "rejected", "rejected", item.out.Reason), true
		}
	}
	return contracts.DeployWorkflowOutput{}, false
}

func runProvisionPivotStage(ctx workflow.Context, st *processState) (contracts.DeployWorkflowOutput, bool) {
	st.status.CurrentStage = "provision-and-rollout"
	_ = machines.Transition(&st.input.Run, contracts.RunStatusProvisioning)
	_ = machines.Transition(&st.input.Run, contracts.RunStatusDeploying)
	st.dispatched = true
	out, actErr := dispatchProvisionWithPolicy(ctx, st)
	if actErr != nil {
		return handleProvisionFailure(ctx, st, kernelorch.StepOutcome{Class: kernelorch.ClassTransient, Reason: actErr.Error()}), true
	}
	if !out.Succeeded {
		return handleProvisionFailure(ctx, st, out), true
	}
	applyProvisionSuccess(st, out)
	return contracts.DeployWorkflowOutput{}, false
}

func dispatchProvisionWithPolicy(ctx workflow.Context, st *processState) (kernelorch.StepOutcome, error) {
	actCtx := stepActivityContext(ctx, st)
	task := buildStepTask(ctx, st, "provision-workload", stepContractProvision, st.activityInput)
	var out kernelorch.StepOutcome
	err := workflow.ExecuteActivity(actCtx, stepContractProvision, task).Get(ctx, &out)
	if err == nil && !out.Succeeded && out.Class == kernelorch.ClassUnknown {
		return resolveUnknownProvision(ctx, st, task)
	}
	if err == nil && !out.Succeeded && out.Class == kernelorch.ClassTransient && out.AttemptsExhausted {
		if st.policy.RetrySleep > 0 {
			_ = workflow.Sleep(ctx, st.policy.RetrySleep)
		}
		err = workflow.ExecuteActivity(actCtx, stepContractProvision, task).Get(ctx, &out)
	}
	return out, err
}

func resolveUnknownProvision(ctx workflow.Context, st *processState, provTask kernelorch.StepTask) (kernelorch.StepOutcome, error) {
	actCtx := stepActivityContext(ctx, st)
	lookupTask := provTask
	lookupTask.StepContract = stepContractLookup
	var lookupOut kernelorch.StepOutcome
	if err := workflow.ExecuteActivity(actCtx, stepContractLookup, lookupTask).Get(ctx, &lookupOut); err == nil && lookupOut.Succeeded {
		return lookupOut, nil
	}
	var retryOut kernelorch.StepOutcome
	err := workflow.ExecuteActivity(actCtx, stepContractProvision, provTask).Get(ctx, &retryOut)
	return retryOut, err
}

func applyProvisionSuccess(st *processState, out kernelorch.StepOutcome) {
	var runPatch contracts.DeploymentRun
	if json.Unmarshal(out.Output, &runPatch) == nil {
		st.input.Run.EndpointURL = runPatch.EndpointURL
		st.input.Run.Stages = append(st.input.Run.Stages, runPatch.Stages...)
	}
	st.provisioned = true
	st.status.PivotReached = true
	st.status.StagesCompleted = append(st.status.StagesCompleted, "provision-and-rollout")
}

func handleProvisionFailure(ctx workflow.Context, st *processState, out kernelorch.StepOutcome) contracts.DeployWorkflowOutput {
	var runPatch contracts.DeploymentRun
	if json.Unmarshal(out.Output, &runPatch) == nil {
		st.input.Run.Stages = append(st.input.Run.Stages, runPatch.Stages...)
	}
	st.noChange = isNonMutatingFailure(out.Class)
	if runCompensateIfNeeded(ctx, st) {
		return failWorkflowOutput(st, contracts.RunStatusFailed, "compensated", string(out.Class), out.Reason)
	}
	return failWorkflowOutput(st, contracts.RunStatusFailed, "failed", string(out.Class), out.Reason)
}

func isNonMutatingFailure(class kernelorch.FailureClass) bool {
	switch class {
	case kernelorch.ClassRejected, kernelorch.ClassInvalid, kernelorch.ClassCredential, kernelorch.ClassConflict, kernelorch.ClassNotFound:
		return true
	}
	return false
}

func runCompensateIfNeeded(ctx workflow.Context, st *processState) bool {
	if !st.dispatched || st.noChange {
		return false
	}
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	rState := rules.RoutingState{PivotReached: st.status.PivotReached, ProvisionSucceeded: st.provisioned, Cancelled: st.cancelled}
	if !rules.EvaluateCompensationBranch(rState, workflow.Now(ctx)) {
		return false
	}
	task := buildStepTask(ctx, st, "provision-workload", stepContractCompensate, st.activityInput)
	task.IdempotencyKey += ":compensate"
	task.OnBehalfOf.StepKey = task.IdempotencyKey
	var compOut kernelorch.StepOutcome
	err := workflow.ExecuteActivity(stepActivityContext(ctx, st), stepContractCompensate, task).Get(ctx, &compOut)
	if err == nil && compOut.Succeeded {
		appendDecodedStage(st, compOut.Output)
		return true
	}
	return false
}

func runPostDeployStage(ctx workflow.Context, st *processState) (contracts.DeployWorkflowOutput, bool) {
	rState := rules.RoutingState{HasPostDeploy: st.input.HasPostDeploy, ProvisionSucceeded: st.provisioned, Cancelled: st.cancelled}
	if !rules.EvaluatePostDeployBranch(rState, workflow.Now(ctx)) {
		return contracts.DeployWorkflowOutput{}, false
	}
	st.status.CurrentStage = "postdeploy-governance"
	task := buildStepTask(ctx, st, "evaluate-postdeploy", stepContractPostDeploy, st.activityInput)
	var out kernelorch.StepOutcome
	err := workflow.ExecuteActivity(stepActivityContext(ctx, st), stepContractPostDeploy, task).Get(ctx, &out)
	appendDecodedStages(st, out.Output)
	if err != nil {
		return failWorkflowOutput(st, contracts.RunStatusFailed, "failed", "unavailable", err.Error()), true
	}
	if !out.Succeeded && !out.Degraded {
		return failWorkflowOutput(st, contracts.RunStatusFailed, "failed", string(out.Class), out.Reason), true
	}
	st.status.StagesCompleted = append(st.status.StagesCompleted, "postdeploy-governance")
	return contracts.DeployWorkflowOutput{}, false
}

func failWorkflowOutput(st *processState, status contracts.RunStatus, outcome, errKind, reason string) contracts.DeployWorkflowOutput {
	_ = machines.Transition(&st.input.Run, status)
	st.input.Run.FailureReason = reason
	st.input.Run.UpdatedAt = st.status.UpdatedAt
	st.status.OutcomeReason = reason
	return contracts.DeployWorkflowOutput{Run: st.input.Run, Outcome: outcome, ErrKind: errKind, Reason: reason}
}

func finalizeCancelled(ctx workflow.Context, st *processState) ([]byte, error) {
	runCompensateIfNeeded(ctx, st)
	return finalizeProcessOutcome(ctx, st, failWorkflowOutput(st, contracts.RunStatusFailed, "cancelled", "cancelled", st.cancelReason))
}

func finalizeCompleted(ctx workflow.Context, st *processState) ([]byte, error) {
	_ = machines.Transition(&st.input.Run, contracts.RunStatusReady)
	st.input.Run.UpdatedAt = workflow.Now(ctx)
	return finalizeProcessOutcome(ctx, st, contracts.DeployWorkflowOutput{Run: st.input.Run, Outcome: "completed"})
}

func finalizeProcessOutcome(ctx workflow.Context, st *processState, out contracts.DeployWorkflowOutput) ([]byte, error) {
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	st.status.CurrentStage = "outcome"
	st.status.State = kernelorch.StateCompleting
	payload, _ := json.Marshal(out)
	task := buildStepTask(ctx, st, "record-outcome", stepContractRecordOutcome, payload)
	task.IdempotencyKey = st.input.Run.TenantID + ":" + rules.ProcessIDDeployWorkload + ":" + st.input.Run.ID + ":outcome:" + out.Outcome
	task.OnBehalfOf.StepKey = task.IdempotencyKey
	recOut, err := executeRecordOutcomeWithRetry(ctx, st, task)
	st.status.UpdatedAt = workflow.Now(ctx)
	if err != nil || !recOut.Succeeded {
		st.status.OutcomeReason = outcomeFailureReason(recOut, err)
		return nil, fmt.Errorf("record-outcome failed in completing state: %s", st.status.OutcomeReason)
	}
	st.status.State = kernelorch.InstanceState(out.Outcome)
	return json.Marshal(out)
}

func executeRecordOutcomeWithRetry(ctx workflow.Context, st *processState, task kernelorch.StepTask) (kernelorch.StepOutcome, error) {
	actCtx := stepActivityContext(ctx, st)
	var recOut kernelorch.StepOutcome
	err := workflow.ExecuteActivity(actCtx, stepContractRecordOutcome, task).Get(ctx, &recOut)
	if err == nil && recOut.Succeeded {
		return recOut, nil
	}
	if err != nil || recOut.Class == kernelorch.ClassTransient || recOut.Class == kernelorch.ClassLost {
		if st.policy.RetrySleep > 0 {
			_ = workflow.Sleep(ctx, st.policy.RetrySleep)
		}
		err = workflow.ExecuteActivity(actCtx, stepContractRecordOutcome, task).Get(ctx, &recOut)
	}
	return recOut, err
}

func outcomeFailureReason(recOut kernelorch.StepOutcome, err error) string {
	if err != nil {
		return err.Error()
	}
	if recOut.Reason != "" {
		return recOut.Reason
	}
	return string(recOut.Class)
}
