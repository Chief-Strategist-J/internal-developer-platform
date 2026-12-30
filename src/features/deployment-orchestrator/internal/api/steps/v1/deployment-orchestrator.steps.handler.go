/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR STEPS HANDLER (Role 02s, H-71)

 1. Role:
    - Implements the 9 published step contracts for deployment-orchestrator:
    verify-identity, assess-image, check-policy, evaluate-predeploy, provision-workload,
    compensate-workload, lookup-workload, evaluate-postdeploy, and record-outcome.
 2. Invariants:
    - ZERO Temporal SDK imports; delegates strictly to own feature ports/adapters.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package stepsv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/infra/observability/instrument"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

const stepResultSaveAttempts = 3

const (
	ContractVerifyIdentity    = "deployment-orchestrator.verify-identity@v1"
	ContractAssessImage       = "deployment-orchestrator.assess-image@v1"
	ContractCheckPolicy       = "deployment-orchestrator.check-policy@v1"
	ContractEvaluatePreDeploy = "deployment-orchestrator.evaluate-predeploy@v1"
	ContractProvisionWorkload = "deployment-orchestrator.provision-workload@v1"
	ContractCompensate        = "deployment-orchestrator.compensate-workload@v1"
	ContractLookupWorkload    = "deployment-orchestrator.lookup-workload@v1"
	ContractEvaluatePost      = "deployment-orchestrator.evaluate-postdeploy@v1"
	ContractRecordOutcome     = "deployment-orchestrator.record-outcome@v1"
)

type StepHandlerDeps struct {
	Repo       ports.OrchestratorRepositoryPort
	Durability ports.OrchestrationDurabilityPort
	Security   ports.SecurityGatePort
	Policy     ports.PolicyGatePort
	Identity   ports.IdentityGatePort
	Ecosystem  ports.EcosystemGovernancePort
	Rollout    ports.RolloutExecutorPort
	Lifecycle  ports.WorkloadLifecyclePort
	Finish     func(ctx context.Context, req contracts.DeployRequest, actorID, internalURL string) (string, []contracts.StageResult, error)
	Retract    func(ctx context.Context, req contracts.DeployRequest, actorID string) error
}

func requesterOf(raw []byte, req contracts.DeployRequest) string {
	var in contracts.DeployWorkflowInput
	if err := json.Unmarshal(raw, &in); err == nil && in.Run.TriggeredBy != "" {
		return in.Run.TriggeredBy
	}
	return req.DelegatingSubject
}

type DeploymentStepsHandler struct {
	deps StepHandlerDeps
}

func NewDeploymentStepsHandler(deps StepHandlerDeps) *DeploymentStepsHandler {
	return &DeploymentStepsHandler{deps: deps}
}

func (h *DeploymentStepsHandler) StepBindings(chain *middleware.StepChain) []orchestration.StepBinding {
	entries := []struct {
		contract string
		fn       orchestration.StepHandlerFunc
	}{
		{ContractVerifyIdentity, h.VerifyIdentity},
		{ContractAssessImage, h.AssessImage},
		{ContractCheckPolicy, h.CheckPolicy},
		{ContractEvaluatePreDeploy, h.EvaluatePreDeploy},
		{ContractProvisionWorkload, h.ProvisionWorkload},
		{ContractCompensate, h.CompensateWorkload},
		{ContractLookupWorkload, h.LookupWorkload},
		{ContractEvaluatePost, h.EvaluatePostDeploy},
		{ContractRecordOutcome, h.RecordOutcome},
	}
	out := make([]orchestration.StepBinding, 0, len(entries))
	for _, e := range entries {
		out = append(out, orchestration.StepBinding{
			Contract: e.contract,
			Roles:    []string{"orchestration-worker"},
			Handler:  wrapWithM04Chain(chain, e.contract, tracedStep(e.contract, e.fn)),
		})
	}
	return out
}

func tracedStep(contract string, fn orchestration.StepHandlerFunc) orchestration.StepHandlerFunc {
	name := strings.Replace(strings.TrimSuffix(contract, "@v1"), ".", ".step.", 1)
	return func(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
		return instrument.SpanResult(ctx, name, func(ctx context.Context) (orchestration.StepOutcome, error) {
			return fn(ctx, task)
		}, attribute.String("app.saga.id", task.InstanceID), attribute.String("app.saga.step", task.StepID))
	}
}

func invalidPayload(ctx context.Context, prefix string, err error) orchestration.StepOutcome {
	_ = instrument.Span(ctx, "deployment-orchestrator.step.decode_payload", func(context.Context) error {
		return instrument.FromExternal(err)
	})
	return invalidOutcome(prefix + err.Error())
}

func wrapWithM04Chain(chain *middleware.StepChain, contract string, fn orchestration.StepHandlerFunc) orchestration.StepHandlerFunc {
	if chain == nil {
		return fn
	}
	chain.RegisterContracts(contract)
	return func(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
		return chain.Execute(ctx, task, fn)
	}
}

func (h *DeploymentStepsHandler) VerifyIdentity(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Identity == nil {
		return marshalStageOutcome(ctx, h.deps.Durability, task, contracts.StageResult{Stage: "identity-integration", Status: contracts.StageStatusPassed, Message: "identity gate not configured"}), nil
	}
	start := time.Now()
	allowed, reason, callErr := h.deps.Identity.CheckCallerIdentity(ctx, req)
	return h.finishGateStep(ctx, task, gateEvalInput{"identity-integration", "caller identity and trust verified", allowed, reason, time.Since(start).Milliseconds(), callErr}), nil
}

func (h *DeploymentStepsHandler) AssessImage(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Security == nil {
		return h.failClosedGate(ctx, task, "image-security", "image-security bridge unavailable"), nil
	}
	start := time.Now()
	allowed, reason, callErr := h.deps.Security.CheckImageAdmission(ctx, req)
	return h.finishGateStep(ctx, task, gateEvalInput{"image-security", "image digest admitted", allowed, reason, time.Since(start).Milliseconds(), callErr}), nil
}

func (h *DeploymentStepsHandler) CheckPolicy(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Policy == nil {
		return h.failClosedGate(ctx, task, "policy-as-code", "policy-as-code bridge unavailable"), nil
	}
	start := time.Now()
	allowed, reason, callErr := h.deps.Policy.CheckPolicyAdmission(ctx, req)
	return h.finishGateStep(ctx, task, gateEvalInput{"policy-as-code", "policy admission passed", allowed, reason, time.Since(start).Milliseconds(), callErr}), nil
}

func (h *DeploymentStepsHandler) EvaluatePreDeploy(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	var in contracts.DeployWorkflowInput
	if err := json.Unmarshal(task.Payload, &in); err != nil {
		return invalidPayload(ctx, "invalid workflow payload: ", err), nil
	}
	if h.deps.Ecosystem == nil {
		return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{succeeded: true}), nil
	}
	stages, reason, callErr := h.deps.Ecosystem.RunPreDeployChecks(ctx, in.Run.ID, in.Request)
	if callErr != nil {
		return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{stages: stages, class: mapErrToFailureClass(callErr), reason: callErr.Error()}), nil
	}
	if reason != "" {
		return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{stages: stages, class: orchestration.ClassRejected, reason: reason}), nil
	}
	return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{stages: stages, succeeded: true}), nil
}

func (h *DeploymentStepsHandler) ProvisionWorkload(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Rollout == nil {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassTransient, AttemptsExhausted: true, Reason: "rollout executor unavailable"}, nil
	}
	start := time.Now()
	endpointURL, deployErr := h.deps.Rollout.ProvisionAndDeploy(ctx, req)
	if deployErr != nil {
		return h.failedProvisionOutcome(ctx, task, time.Since(start).Milliseconds(), deployErr), nil
	}
	var exposed []contracts.StageResult
	if h.deps.Finish != nil {
		var readyErr error
		if endpointURL, exposed, readyErr = h.deps.Finish(ctx, req, requesterOf(task.Payload, req), endpointURL); readyErr != nil {
			return h.unreadyProvisionOutcome(time.Since(start).Milliseconds(), readyErr), nil
		}
	}
	return h.succeededProvisionOutcome(ctx, task, endpointURL, time.Since(start).Milliseconds(), exposed), nil
}

func (h *DeploymentStepsHandler) unreadyProvisionOutcome(dur int64, err error) orchestration.StepOutcome {
	stage := contracts.StageResult{Stage: "provision-and-rollout", Status: contracts.StageStatusFailed, Message: err.Error(), DurationMs: dur}
	raw, _ := json.Marshal(contracts.DeploymentRun{Stages: []contracts.StageResult{stage}, FailureReason: err.Error()})
	return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassDeadline, Reason: err.Error(), Output: raw}
}

func (h *DeploymentStepsHandler) failedProvisionOutcome(ctx context.Context, task orchestration.StepTask, dur int64, deployErr error) orchestration.StepOutcome {
	stage := contracts.StageResult{Stage: "provision-and-rollout", Status: contracts.StageStatusFailed, Message: deployErr.Error(), DurationMs: dur}
	raw, _ := json.Marshal(contracts.DeploymentRun{Stages: []contracts.StageResult{stage}, FailureReason: deployErr.Error()})
	out := orchestration.StepOutcome{
		Succeeded: false, Class: mapErrToFailureClass(deployErr),
		AttemptsExhausted: isExhaustedErr(deployErr), Reason: deployErr.Error(), Output: raw,
	}
	return persistStepResult(ctx, h.deps.Durability, task, out)
}

func (h *DeploymentStepsHandler) succeededProvisionOutcome(ctx context.Context, task orchestration.StepTask, endpointURL string, dur int64, exposed []contracts.StageResult) orchestration.StepOutcome {
	stage := contracts.StageResult{Stage: "provision-and-rollout", Status: contracts.StageStatusPassed, Message: "kubernetes namespace, deployment, and service reconciled", DurationMs: dur}
	raw, _ := json.Marshal(contracts.DeploymentRun{EndpointURL: endpointURL, Stages: append([]contracts.StageResult{stage}, exposed...)})
	out := orchestration.StepOutcome{Succeeded: true, Output: raw}
	return persistStepResult(ctx, h.deps.Durability, task, out)
}

func (h *DeploymentStepsHandler) CompensateWorkload(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Lifecycle == nil {
		return marshalStageOutcome(ctx, h.deps.Durability, task, contracts.StageResult{Stage: "compensate-workload", Status: contracts.StageStatusPassed, Message: "no compensation lifecycle required"}), nil
	}
	if compErr := h.deps.Lifecycle.CompensateWorkload(ctx, req); compErr != nil {
		return orchestration.StepOutcome{Succeeded: false, Class: mapErrToFailureClass(compErr), AttemptsExhausted: true, Reason: compErr.Error()}, nil
	}
	if h.deps.Retract != nil {
		if retractErr := h.deps.Retract(ctx, req, requesterOf(task.Payload, req)); retractErr != nil {
			return orchestration.StepOutcome{Succeeded: false, Class: mapErrToFailureClass(retractErr), AttemptsExhausted: true, Reason: retractErr.Error()}, nil
		}
	}
	return marshalStageOutcome(ctx, h.deps.Durability, task, contracts.StageResult{Stage: "compensate-workload", Status: contracts.StageStatusPassed, Message: "workload resources created by this run compensated; pre-existing resources kept"}), nil
}

func (h *DeploymentStepsHandler) LookupWorkload(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	req, err := decodeDeployRequest(task.Payload)
	if err != nil {
		return invalidPayload(ctx, "", err), nil
	}
	if h.deps.Lifecycle == nil {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassNotFound, Reason: "workload lookup unavailable"}, nil
	}
	endpointURL, found, lookupErr := h.deps.Lifecycle.LookupWorkload(ctx, req)
	if lookupErr != nil {
		return orchestration.StepOutcome{Succeeded: false, Class: mapErrToFailureClass(lookupErr), Reason: lookupErr.Error()}, nil
	}
	if !found {
		return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassNotFound, Reason: "workload not yet materialized"}, nil
	}
	raw, _ := json.Marshal(contracts.DeploymentRun{EndpointURL: endpointURL})
	return orchestration.StepOutcome{Succeeded: true, Output: raw}, nil
}

func (h *DeploymentStepsHandler) EvaluatePostDeploy(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	var in contracts.DeployWorkflowInput
	if err := json.Unmarshal(task.Payload, &in); err != nil {
		return invalidPayload(ctx, "invalid workflow payload: ", err), nil
	}
	if h.deps.Ecosystem == nil {
		return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{succeeded: true}), nil
	}
	stages, callErr := h.deps.Ecosystem.RunPostDeployChecks(ctx, in.Run.ID, in.Request)
	if callErr != nil {
		return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{stages: stages, class: mapErrToFailureClass(callErr), reason: callErr.Error()}), nil
	}
	return marshalStagesOutcome(ctx, h.deps.Durability, task, stagesOutcomeSpec{stages: stages, succeeded: true}), nil
}

type atomicStepRunOutcomeRepo interface {
	SaveRunOutcomeAndOutbox(ctx context.Context, run contracts.DeploymentRun, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord, stepRec *contracts.StepResultRecord) error
}

func (h *DeploymentStepsHandler) RecordOutcome(ctx context.Context, task orchestration.StepTask) (orchestration.StepOutcome, error) {
	var outIn contracts.DeployWorkflowOutput
	if err := json.Unmarshal(task.Payload, &outIn); err != nil {
		return invalidPayload(ctx, "invalid outcome payload: ", err), nil
	}
	now := time.Now().UTC()
	outIn.Run.UpdatedAt = now
	raw, _ := json.Marshal(outIn.Run)
	out := orchestration.StepOutcome{Succeeded: true, Output: raw}
	stepRec := buildOutcomeStepRecord(task, out)
	atomicHandled, err := h.persistOutcomeRunAndOutbox(ctx, task, outIn, now, stepRec)
	if err != nil {
		return orchestration.StepOutcome{Succeeded: false, Class: mapErrToFailureClass(err), Reason: err.Error()}, nil
	}
	if atomicHandled {
		return out, nil
	}
	return persistStepResult(ctx, h.deps.Durability, task, out), nil
}

func buildOutcomeStepRecord(task orchestration.StepTask, out orchestration.StepOutcome) *contracts.StepResultRecord {
	if task.IdempotencyKey == "" {
		return nil
	}
	return &contracts.StepResultRecord{
		ID: stepResultRecordID(task), TenantID: task.TenantID, StepKey: task.IdempotencyKey,
		StepContract: task.StepContract, OutcomeClass: string(out.Class), Reason: out.Reason,
		Succeeded: out.Succeeded, OutputJSON: out.Output, FencingToken: task.FencingToken,
	}
}

func (h *DeploymentStepsHandler) persistOutcomeRunAndOutbox(ctx context.Context, task orchestration.StepTask, outIn contracts.DeployWorkflowOutput, now time.Time, stepRec *contracts.StepResultRecord) (bool, error) {
	payload, _ := json.Marshal(outIn.Run.WithoutPersonalData())
	outcome := contracts.ProcessOutcomeRecord{
		ID: "pout_" + outIn.Run.ID, TenantID: outIn.Run.TenantID,
		ProcessID: task.ProcessID, InstanceID: task.InstanceID, RunID: outIn.Run.ID,
		Outcome: outIn.Outcome, Reason: outIn.Reason, EndpointURL: outIn.Run.EndpointURL,
		Stages: outIn.Run.Stages, RecordedAt: now,
	}
	event := contracts.OutboxEventRecord{
		ID: "ev_" + outIn.Run.ID + "_" + outIn.Outcome, TenantID: outIn.Run.TenantID,
		AggregateID: outIn.Run.ID, EventType: "deployment-orchestrator.deploy-workload." + outIn.Outcome + ".v1",
		SchemaVersion: "v1", Visibility: "internal", PayloadJSON: payload, OccurredAt: now,
	}
	if atomic, ok := h.deps.Repo.(atomicStepRunOutcomeRepo); ok {
		return true, atomic.SaveRunOutcomeAndOutbox(context.WithoutCancel(ctx), outIn.Run, outcome, event, stepRec)
	}
	if h.deps.Durability != nil {
		if err := h.deps.Durability.SaveOutcomeAndOutbox(context.WithoutCancel(ctx), outcome, event); err != nil {
			return false, err
		}
	}
	if h.deps.Repo != nil {
		return false, h.deps.Repo.UpdateRun(context.WithoutCancel(ctx), outIn.Run)
	}
	return false, nil
}

func (h *DeploymentStepsHandler) failClosedGate(ctx context.Context, task orchestration.StepTask, stageName, reason string) orchestration.StepOutcome {
	stage := contracts.StageResult{Stage: stageName, Status: contracts.StageStatusFailed, Message: reason}
	raw, _ := json.Marshal(stage)
	out := orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassTransient, AttemptsExhausted: true, Reason: reason, Output: raw}
	return persistStepResult(ctx, h.deps.Durability, task, out)
}

type gateEvalInput struct {
	stageName string
	passMsg   string
	allowed   bool
	reason    string
	durMs     int64
	callErr   error
}

func (h *DeploymentStepsHandler) finishGateStep(ctx context.Context, task orchestration.StepTask, in gateEvalInput) orchestration.StepOutcome {
	if in.callErr != nil {
		stage := contracts.StageResult{Stage: in.stageName, Status: contracts.StageStatusFailed, Message: in.callErr.Error(), DurationMs: in.durMs}
		raw, _ := json.Marshal(stage)
		out := orchestration.StepOutcome{Succeeded: false, Class: mapErrToFailureClass(in.callErr), AttemptsExhausted: isExhaustedErr(in.callErr), Reason: in.callErr.Error(), Output: raw}
		return persistStepResult(ctx, h.deps.Durability, task, out)
	}
	if !in.allowed {
		stage := contracts.StageResult{Stage: in.stageName, Status: contracts.StageStatusBlocked, Message: in.reason, DurationMs: in.durMs}
		raw, _ := json.Marshal(stage)
		out := orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassRejected, Reason: in.reason, Output: raw}
		return persistStepResult(ctx, h.deps.Durability, task, out)
	}
	msg := in.passMsg
	if in.reason != "" {
		msg += ": " + in.reason
	}
	return marshalStageOutcome(ctx, h.deps.Durability, task, contracts.StageResult{
		Stage: in.stageName, Status: contracts.StageStatusPassed, Message: msg, DurationMs: in.durMs,
	})
}

func decodeDeployRequest(raw []byte) (contracts.DeployRequest, error) {
	var in contracts.DeployWorkflowInput
	if err := json.Unmarshal(raw, &in); err == nil && in.Request.ServiceName != "" {
		return in.Request, nil
	}
	var req contracts.DeployRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return contracts.DeployRequest{}, err
	}
	return req, nil
}

func invalidOutcome(reason string) orchestration.StepOutcome {
	return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassInvalid, Reason: reason}
}

func marshalStageOutcome(ctx context.Context, store ports.OrchestrationDurabilityPort, task orchestration.StepTask, stage contracts.StageResult) orchestration.StepOutcome {
	raw, _ := json.Marshal(stage)
	out := orchestration.StepOutcome{Succeeded: true, Output: raw}
	return persistStepResult(ctx, store, task, out)
}

type stagesOutcomeSpec struct {
	stages    []contracts.StageResult
	succeeded bool
	class     orchestration.FailureClass
	reason    string
}

func marshalStagesOutcome(ctx context.Context, store ports.OrchestrationDurabilityPort, task orchestration.StepTask, spec stagesOutcomeSpec) orchestration.StepOutcome {
	raw, _ := json.Marshal(spec.stages)
	out := orchestration.StepOutcome{
		Succeeded:         spec.succeeded,
		Class:             spec.class,
		AttemptsExhausted: spec.class == orchestration.ClassTransient,
		Reason:            spec.reason,
		Output:            raw,
	}
	return persistStepResult(ctx, store, task, out)
}

func isFinalStepOutcome(out orchestration.StepOutcome) bool {
	if out.Succeeded {
		return true
	}
	switch out.Class {
	case orchestration.ClassTransient, orchestration.ClassThrottled, orchestration.ClassUnknown,
		orchestration.ClassConflict, orchestration.ClassDeadline, orchestration.ClassLost, orchestration.ClassCancelled:
		return false
	default:
		return true
	}
}

func persistStepResult(ctx context.Context, store ports.OrchestrationDurabilityPort, task orchestration.StepTask, out orchestration.StepOutcome) orchestration.StepOutcome {
	if store == nil || task.IdempotencyKey == "" || !isFinalStepOutcome(out) {
		return out
	}
	rec := contracts.StepResultRecord{
		ID:           stepResultRecordID(task),
		TenantID:     task.TenantID,
		StepKey:      task.IdempotencyKey,
		StepContract: task.StepContract,
		OutcomeClass: string(out.Class),
		Reason:       out.Reason,
		Succeeded:    out.Succeeded,
		OutputJSON:   out.Output,
		FencingToken: task.FencingToken,
	}
	var saveErr error
	for attempt := 0; attempt < stepResultSaveAttempts; attempt++ {
		if saveErr = store.SaveStepResult(context.WithoutCancel(ctx), rec); saveErr == nil {
			return out
		}
	}
	return orchestration.StepOutcome{Succeeded: false, Class: orchestration.ClassTransient, Reason: "step result not durably recorded: " + saveErr.Error()}
}

func stepResultRecordID(task orchestration.StepTask) string {
	sum := sha256.Sum256([]byte(task.IdempotencyKey))
	return "sres_" + hex.EncodeToString(sum[:])
}

func mapErrToFailureClass(err error) orchestration.FailureClass {
	var portErr *kernel.PortError
	if errors.As(err, &portErr) {
		return orchestration.PortErrorToFailureClass(portErr.Kind)
	}
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) && appErr.CanonicalCode == "OVERLOADED" {
		return orchestration.ClassThrottled
	}
	if errors.Is(err, context.DeadlineExceeded) || (appErr != nil && appErr.StatusCode == http.StatusGatewayTimeout) {
		return orchestration.ClassDeadline
	}
	switch {
	case sharedErrors.IsForbiddenError(err):
		return orchestration.ClassRejected
	case sharedErrors.IsDownstreamUnavailableError(err):
		return orchestration.ClassTransient
	case sharedErrors.IsConflictError(err):
		return orchestration.ClassConflict
	case sharedErrors.IsNotFoundError(err):
		return orchestration.ClassNotFound
	case sharedErrors.IsUnauthorizedError(err):
		return orchestration.ClassCredential
	default:
		return orchestration.ClassInvalid
	}
}

func isExhaustedErr(err error) bool {
	var portErr *kernel.PortError
	if errors.As(err, &portErr) {
		return portErr.AttemptsExhausted || portErr.Kind == kernel.PortErrorUnavailable
	}
	return sharedErrors.IsDownstreamUnavailableError(err)
}
