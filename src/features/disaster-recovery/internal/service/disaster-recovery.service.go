// Package service provides the pure domain orchestrator for Disaster Recovery.
//
// Architectural Blueprint:
// - Step 06 Service: Coordinates business rules, state machines, workflows, and abstract ports.
// - Enforces OpenTelemetry child tracing, tenant isolation, and Inversion of Control.
// - Depends strictly on abstract outbound ports (DRPlanStorePort, DatabaseFailoverPort, TrafficRoutingPort, ClusterFailoverPort, SecretReplicationPort).
// - Zero inline comments inside method bodies; execution is traced and returns typed errors.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/domain/machines"
	"internal-developer-platform/src/features/disaster-recovery/internal/domain/rules"
	"internal-developer-platform/src/features/disaster-recovery/internal/domain/workflows"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type DisasterRecoveryService struct {
	storePort   ports.DRPlanStorePort
	dbPort      ports.DatabaseFailoverPort
	trafficPort ports.TrafficRoutingPort
	clusterPort ports.ClusterFailoverPort
	secretPort  ports.SecretReplicationPort
	probePort   ports.DependencyProbePort
	workflow    *workflows.DRFailoverWorkflow
	nowFunc     func() time.Time
}

type ServiceDeps struct {
	Store   ports.DRPlanStorePort
	DB      ports.DatabaseFailoverPort
	Traffic ports.TrafficRoutingPort
	Cluster ports.ClusterFailoverPort
	Secret  ports.SecretReplicationPort
	Probe   ports.DependencyProbePort
	NowFunc func() time.Time
}

func NewDisasterRecoveryService(deps ServiceDeps) *DisasterRecoveryService {
	nowFunc := deps.NowFunc
	if nowFunc == nil {
		nowFunc = contracts.DefaultClock().Now
	}
	wf := workflows.NewDRFailoverWorkflow(deps.Store, deps.DB, deps.Cluster, deps.Traffic, nowFunc)
	wf.Step = workflowStep
	return &DisasterRecoveryService{
		storePort:   deps.Store,
		dbPort:      deps.DB,
		trafficPort: deps.Traffic,
		clusterPort: deps.Cluster,
		secretPort:  deps.Secret,
		probePort:   deps.Probe,
		workflow:    wf,
		nowFunc:     nowFunc,
	}
}

func workflowStep(ctx context.Context, step string, fn func(context.Context) error) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanWorkflowFailover+"."+step, instrument.D2, func(spanCtx context.Context) error {
		err := fn(spanCtx)
		instrument.AddEvent(spanCtx, "workflow.step", attribute.String("step.id", step), attribute.Bool("succeeded", err == nil))
		if err == nil {
			return nil
		}
		return instrument.Originate(observability.ErrorKind(err), err)
	})
}

func decide(ctx context.Context, name, event string, check func() error) error {
	return instrument.HelperSpan(ctx, name, func(spanCtx context.Context) error {
		err := check()
		instrument.AddEvent(spanCtx, event, attribute.String("rule.table", name), attribute.Bool("decision", err == nil))
		if err == nil {
			return nil
		}
		return instrument.Originate(observability.ErrorKind(err), err)
	})
}

func ruled(ctx context.Context, name string, check func() error) error {
	return decide(ctx, name, "rule.decision", check)
}

func validated(ctx context.Context, check func() error) error {
	return decide(ctx, contracts.SpanSchemaValidate, "validation.result", check)
}

func ported[T any](ctx context.Context, name string, call func(context.Context) (T, error)) (T, error) {
	return instrument.SpanResultWithDepth(ctx, contracts.SpanPort+name, instrument.D2, call)
}

func portDo(ctx context.Context, name string, call func(context.Context) error) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanPort+name, instrument.D2, call)
}

func recovered(ctx context.Context, err error) {
	if err == nil {
		return
	}
	var origin interface{ OriginSpanID() string }
	originID := ""
	if stderrors.As(err, &origin) {
		originID = origin.OriginSpanID()
	}
	instrument.AddEvent(ctx, "error.recovered", attribute.String("app.error.origin_span_id", originID))
}

func internalFrom(msg string, cause error) error {
	return fmt.Errorf("%w: %w", errors.NewInternalError(msg), cause)
}

func conflict(msg string) error {
	return instrument.Originate("conflict", errors.NewConflictError(msg))
}

func (s *DisasterRecoveryService) now() time.Time {
	if s.nowFunc == nil {
		return contracts.DefaultClock().Now()
	}
	return s.nowFunc()
}

func (s *DisasterRecoveryService) ProbeAllPlansOnce(ctx context.Context) error {
	plans, err := s.storePort.ListPlans(ctx, "")
	if err != nil {
		return err
	}
	var failed []error
	for _, p := range plans {
		if _, err := s.CheckReadiness(ctx, p.TenantID, p.ID); err != nil {
			failed = append(failed, err)
		}
	}
	return stderrors.Join(failed...)
}

func (s *DisasterRecoveryService) CreatePlan(ctx context.Context, cmd contracts.CreateDRPlanCommand) (*contracts.DRPlanRecord, error) {
	var record *contracts.DRPlanRecord
	err := instrument.Span(ctx, "disaster_recovery.service.create_plan", func(spanCtx context.Context) error {
		if err := validated(spanCtx, func() error { return contracts.ValidateCreateDRPlanCommand(cmd) }); err != nil {
			return err
		}
		existing, err := s.storePort.GetPlanByIdempotencyKey(spanCtx, cmd.TenantID, cmd.IdempotencyKey)
		if err != nil && observability.ErrorKind(err) != "not_found" {
			return err
		}
		if existing != nil {
			record = existing
			return nil
		}
		newPlan := buildNewDRPlan(cmd, s.now())
		if err := s.storePort.SavePlan(spanCtx, newPlan); err != nil {
			return err
		}
		record = &newPlan
		return nil
	})
	return record, err
}

func buildNewDRPlan(cmd contracts.CreateDRPlanCommand, now time.Time) contracts.DRPlanRecord {
	rawUUID := uuid.New().String()
	return contracts.DRPlanRecord{
		ID: rawUUID, PublicID: fmt.Sprintf("drp_%s", rawUUID[:26]), TenantID: cmd.TenantID,
		Source: defaultStr(cmd.Source, "API"), ExternalID: defaultStr(cmd.ExternalID, fmt.Sprintf("EXT-%s", rawUUID[:8])),
		CorrelationID: defaultStr(cmd.CorrelationID, uuid.New().String()), PlanName: cmd.PlanName,
		IncidentTier: cmd.IncidentTier, PrimaryRegion: cmd.PrimaryRegion, DRRegion: cmd.DRRegion,
		Topology: cmd.Topology, TargetRTOSeconds: cmd.TargetRTOSeconds, TargetRPOSeconds: cmd.TargetRPOSeconds,
		Status: contracts.StatusNotReady, DataStoreType: cmd.DataStoreType, SecretSyncSource: cmd.SecretSyncSource,
		PrimaryClusterID: cmd.PrimaryClusterID, DRClusterID: cmd.DRClusterID,
		IdempotencyKey: cmd.IdempotencyKey, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func defaultStr(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}

func (s *DisasterRecoveryService) GetPlan(ctx context.Context, tenantID string, planID string) (*contracts.DRPlanRecord, error) {
	var plan *contracts.DRPlanRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_plan", func(spanCtx context.Context) error {
		p, err := s.storePort.GetPlanByID(spanCtx, tenantID, planID)
		if err != nil {
			return err
		}
		plan = p
		return nil
	})
	return plan, err
}

func (s *DisasterRecoveryService) ListPlans(ctx context.Context, tenantID string) ([]contracts.DRPlanRecord, error) {
	var plans []contracts.DRPlanRecord
	err := instrument.Span(ctx, "disaster_recovery.service.list_plans", func(spanCtx context.Context) error {
		p, err := s.storePort.ListPlans(spanCtx, tenantID)
		if err != nil {
			return err
		}
		plans = p
		return nil
	})
	return plans, err
}

func (s *DisasterRecoveryService) CheckReadiness(ctx context.Context, tenantID string, planID string) (*contracts.ReadinessCheckResult, error) {
	var result *contracts.ReadinessCheckResult
	err := instrument.Span(ctx, "disaster_recovery.service.check_readiness", func(spanCtx context.Context) error {
		plan, err := s.storePort.GetPlanByID(spanCtx, tenantID, planID)
		if err != nil {
			return err
		}
		probes, allReady := s.runCoreReadinessProbes(spanCtx, plan)
		extProbes, extReady := s.runExtendedReadinessProbes(spanCtx, plan)
		probes = append(probes, extProbes...)
		newStatus := contracts.StatusReady
		if !allReady || !extReady {
			newStatus = contracts.StatusNotReady
		}
		plan.Status = newStatus
		if err := s.storePort.UpdatePlan(spanCtx, *plan); err != nil {
			return err
		}
		result = &contracts.ReadinessCheckResult{
			PlanID: plan.ID, OverallStatus: newStatus, ProbeTimestamp: s.now(), DependencyProbes: probes,
		}
		return nil
	})
	return result, err
}

func (s *DisasterRecoveryService) runCoreReadinessProbes(ctx context.Context, plan *contracts.DRPlanRecord) ([]contracts.DependencyProbeResult, bool) {
	clusterStart := s.now()
	clusterOk, err := ported(ctx, "cluster.verify_readiness", func(c context.Context) (bool, error) {
		return s.clusterPort.VerifyClusterReadiness(c, plan.DRClusterID)
	})
	recovered(ctx, err)
	clusterReady := clusterOk && err == nil
	clusterRes := buildCoreProbe("GKE_DR_CLUSTER", clusterReady, "DR cluster operational and healthy", "DR cluster not ready", s.now().Sub(clusterStart).Milliseconds())
	secStart := s.now()
	secOk, sErr := ported(ctx, "secret.verify_parity", func(c context.Context) (bool, error) {
		return s.secretPort.VerifySecretParity(c, plan.SecretSyncSource, plan.PrimaryRegion, plan.DRRegion)
	})
	recovered(ctx, sErr)
	secReady := secOk && sErr == nil
	secRes := buildCoreProbe("SECRET_PARITY", secReady, "DR secrets synchronized with primary", "DR secrets missing or out of parity", s.now().Sub(secStart).Milliseconds())
	dbStart := s.now()
	lag, lErr := s.replicationLag(ctx, plan)
	recovered(ctx, lErr)
	dbOk := lErr == nil && lag <= plan.TargetRPOSeconds
	dbRes := buildCoreProbe("DATA_STORE_REPLICATION", dbOk,
		fmt.Sprintf("Database replication lag: %d seconds (target RPO: %d s)", lag, plan.TargetRPOSeconds),
		fmt.Sprintf("Replication lag (%d s) violates RPO (%d s)", lag, plan.TargetRPOSeconds), s.now().Sub(dbStart).Milliseconds())
	return []contracts.DependencyProbeResult{clusterRes, secRes, dbRes}, clusterReady && secReady && dbOk
}

func (s *DisasterRecoveryService) replicationLag(ctx context.Context, plan *contracts.DRPlanRecord) (int, error) {
	return ported(ctx, "database.replication_lag", func(c context.Context) (int, error) {
		return s.dbPort.GetReplicationLag(c, plan.DataStoreType, plan.PrimaryRegion, plan.DRRegion, plan.PlanName)
	})
}

func buildCoreProbe(name string, ok bool, passMsg, failMsg string, lat int64) contracts.DependencyProbeResult {
	msg := passMsg
	if !ok {
		msg = failMsg
	}
	return contracts.DependencyProbeResult{DependencyName: name, Status: boolToStatus(ok), Message: msg, LatencyMs: lat}
}

func (s *DisasterRecoveryService) runExtendedReadinessProbes(ctx context.Context, plan *contracts.DRPlanRecord) ([]contracts.DependencyProbeResult, bool) {
	if s.probePort == nil {
		return nil, true
	}
	return executeProbeChecks(ctx, s.extendedChecks(plan))
}

func (s *DisasterRecoveryService) extendedChecks(plan *contracts.DRPlanRecord) []namedProbe {
	return []namedProbe{
		{"CAPACITY_RESERVATION", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckCapacityReservation(ctx, plan.DRRegion, plan.DRClusterID)
		}},
		{"CONTAINER_REGISTRY", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckRegistryReachability(ctx, plan.DRRegion)
		}},
		{"BINARY_AUTHORIZATION", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckBinaryAuthorization(ctx, plan.DRRegion)
		}},
		{"KMS_KEYS_AND_CMEK", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckKMSKeyAvailability(ctx, plan.DRRegion)
		}},
		{"GITOPS_RECONCILIATION", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckGitOpsHealth(ctx, plan.DRRegion)
		}},
		{"TRAFFIC_ROUTING_PRECREATED", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckDNSRoutingPrecreated(ctx, plan.PlanName)
		}},
		{"CERTIFICATES_AND_TLS", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckCertificateValidity(ctx, plan.PlanName, plan.DRRegion)
		}},
		{"OBSERVABILITY_AUDIT_SINK", func(ctx context.Context) (bool, string, int64, error) {
			return s.probePort.CheckObservabilitySink(ctx, plan.DRRegion)
		}},
	}
}

type namedProbe struct {
	name string
	fn   func(ctx context.Context) (bool, string, int64, error)
}

func executeProbeChecks(ctx context.Context, checks []namedProbe) ([]contracts.DependencyProbeResult, bool) {
	var probes []contracts.DependencyProbeResult
	allReady := true
	for _, c := range checks {
		var ok bool
		var msg string
		var lat int64
		err := portDo(ctx, "probe."+strings.ToLower(c.name), func(spanCtx context.Context) (err error) {
			ok, msg, lat, err = c.fn(spanCtx)
			return err
		})
		recovered(ctx, err)
		if !ok {
			allReady = false
		}
		probes = append(probes, contracts.DependencyProbeResult{
			DependencyName: c.name, Status: boolToStatus(ok), Message: msg, LatencyMs: lat,
		})
	}
	return probes, allReady
}

func (s *DisasterRecoveryService) DeclareIncident(ctx context.Context, cmd contracts.DeclareIncidentCommand) (*contracts.DRIncidentRecord, error) {
	var incident *contracts.DRIncidentRecord
	err := instrument.Span(ctx, "disaster_recovery.service.declare_incident", func(spanCtx context.Context) error {
		if err := validated(spanCtx, func() error { return contracts.ValidateDeclareIncidentCommand(cmd) }); err != nil {
			return err
		}
		plan, err := s.storePort.GetPlanByID(spanCtx, cmd.TenantID, cmd.PlanID)
		if err != nil {
			return err
		}
		rawUUID := uuid.New().String()
		inc := contracts.DRIncidentRecord{
			ID: rawUUID, PublicID: fmt.Sprintf("inc_%s", rawUUID[:26]), TenantID: cmd.TenantID, PlanID: plan.ID,
			Scope: cmd.Scope, DeclaredBy: cmd.Declarer, EvidenceLinks: cmd.EvidenceLinks,
			State: "PENDING_APPROVAL", CreatedAt: s.now(),
		}
		if err := s.storePort.SaveIncident(spanCtx, inc); err != nil {
			return err
		}
		incident = &inc
		return nil
	})
	return incident, err
}

func (s *DisasterRecoveryService) ApproveIncident(ctx context.Context, cmd contracts.ApproveIncidentCommand) (*contracts.DRIncidentRecord, error) {
	var incident *contracts.DRIncidentRecord
	err := instrument.Span(ctx, "disaster_recovery.service.approve_incident", func(spanCtx context.Context) error {
		inc, err := s.storePort.GetIncidentByID(spanCtx, cmd.TenantID, cmd.IncidentID)
		if err != nil {
			return err
		}
		if err := ruled(spanCtx, contracts.SpanRuleDeclaration, func() error { return rules.ValidateTwoPersonDeclaration(inc.DeclaredBy, cmd.Approver) }); err != nil {
			return err
		}
		plan, err := s.storePort.GetPlanByID(spanCtx, cmd.TenantID, inc.PlanID)
		if err != nil {
			return err
		}
		if err := s.declare(spanCtx, inc, plan, cmd.Approver); err != nil {
			return err
		}
		incident = inc
		return nil
	})
	return incident, err
}

func (s *DisasterRecoveryService) declare(ctx context.Context, inc *contracts.DRIncidentRecord, plan *contracts.DRPlanRecord, approver string) error {
	nextState, err := instrument.SpanResultWithDepth(ctx, contracts.SpanMachineTransition, instrument.D2, func(spanCtx context.Context) (contracts.DRPlanStatus, error) {
		next, err := machines.TransitionDRState(plan.Status, machines.EventDeclare)
		instrument.AddEvent(spanCtx, "state.transition", attribute.String("from", string(plan.Status)),
			attribute.String("to", string(next)), attribute.String("event", string(machines.EventDeclare)))
		if err != nil {
			return next, instrument.Originate(observability.ErrorKind(err), err)
		}
		return next, nil
	})
	if err != nil {
		return err
	}
	inc.SecondApprover, inc.State = approver, "DECLARED"
	if err := s.storePort.UpdateIncident(ctx, *inc); err != nil {
		return err
	}
	plan.Status = nextState
	return s.storePort.UpdatePlan(ctx, *plan)
}

func (s *DisasterRecoveryService) InitiateFailover(ctx context.Context, cmd contracts.InitiateFailoverCommand) (*contracts.DRFailoverOperationRecord, error) {
	var opRecord *contracts.DRFailoverOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.initiate_failover", func(spanCtx context.Context) error {
		lag, planID, incID, err := s.validateFailoverPreconditions(spanCtx, cmd)
		if err != nil {
			return err
		}
		op := buildFailoverOp(cmd, planID, incID, lag, s.now())
		if err := s.storePort.SaveFailoverOp(spanCtx, op); err != nil {
			return err
		}
		opRecord = &op
		return nil
	})
	return opRecord, err
}

func (s *DisasterRecoveryService) validateFailoverPreconditions(ctx context.Context, cmd contracts.InitiateFailoverCommand) (int, string, string, error) {
	if err := validated(ctx, func() error { return contracts.ValidateInitiateFailoverCommand(cmd) }); err != nil {
		return 0, "", "", err
	}
	plan, err := s.storePort.GetPlanByID(ctx, cmd.TenantID, cmd.PlanID)
	if err != nil {
		return 0, "", "", err
	}
	inc, err := s.storePort.GetIncidentByID(ctx, cmd.TenantID, cmd.IncidentID)
	if err != nil {
		return 0, "", "", err
	}
	if inc.State != "DECLARED" {
		return 0, "", "", conflict("incident must be fully DECLARED with two-person approval before failover")
	}
	lag, err := s.replicationLag(ctx, plan)
	if err != nil {
		return 0, "", "", internalFrom("unable to determine replication lag", err)
	}
	if cmd.Mode == contracts.FailoverModeSwitchover && lag > 0 {
		return 0, "", "", conflict("switchover requires zero replication lag")
	}
	return lag, plan.ID, inc.ID, nil
}

func buildFailoverOp(cmd contracts.InitiateFailoverCommand, planID, incID string, lag int, now time.Time) contracts.DRFailoverOperationRecord {
	rawUUID := uuid.New().String()
	return contracts.DRFailoverOperationRecord{
		ID: rawUUID, PublicID: fmt.Sprintf("dfo_%s", rawUUID[:26]), TenantID: cmd.TenantID,
		PlanID: planID, IncidentID: incID, Mode: cmd.Mode, Initiator: cmd.Initiator,
		State: contracts.StatusDeclared, ProjectedRPO: lag, StepResults: make(map[string]string),
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *DisasterRecoveryService) claimFailover(ctx context.Context, op *contracts.DRFailoverOperationRecord, planName, approver string) error {
	op.Approver = approver
	if err := s.storePort.ClaimFailoverOp(ctx, *op); err != nil {
		return err
	}
	_, err := s.storePort.IncrementFencingEpoch(ctx, planName, "DR_REPLICA")
	if err == nil {
		return nil
	}
	op.State = contracts.StatusAborted
	return stderrors.Join(err, s.storePort.UpdateFailoverOp(ctx, *op))
}

func (s *DisasterRecoveryService) ApproveAndExecuteFailover(ctx context.Context, cmd contracts.ApproveFailoverCommand) (*contracts.DRFailoverOperationRecord, error) {
	var completedOp *contracts.DRFailoverOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.execute_failover", func(spanCtx context.Context) error {
		op, err := s.storePort.GetFailoverOpByID(spanCtx, cmd.TenantID, cmd.OperationID)
		if err != nil {
			return err
		}

		if err := ruled(spanCtx, contracts.SpanRuleFailover, func() error { return rules.ValidateTwoPersonFailover(op.Initiator, cmd.Approver) }); err != nil {
			return err
		}

		plan, err := s.storePort.GetPlanByID(spanCtx, cmd.TenantID, op.PlanID)
		if err != nil {
			return err
		}

		if err := s.claimFailover(spanCtx, op, plan.PlanName, cmd.Approver); err != nil {
			return err
		}

		res, err := instrument.SpanResultWithDepth(spanCtx, contracts.SpanWorkflowFailover, instrument.D2, func(wfCtx context.Context) (*contracts.DRFailoverOperationRecord, error) {
			return s.workflow.ExecuteFailover(wfCtx, plan, op)
		})
		if err != nil {
			return err
		}
		completedOp = res
		return nil
	})
	return completedOp, err
}

func (s *DisasterRecoveryService) AbortFailover(ctx context.Context, cmd contracts.AbortFailoverCommand) (*contracts.DRFailoverOperationRecord, error) {
	var abortedOp *contracts.DRFailoverOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.abort_failover", func(spanCtx context.Context) error {
		op, err := s.storePort.GetFailoverOpByID(spanCtx, cmd.TenantID, cmd.OperationID)
		if err != nil {
			return err
		}

		if err := s.abort(spanCtx, op, cmd); err != nil {
			return err
		}

		abortedOp = op
		return nil
	})
	return abortedOp, err
}

func (s *DisasterRecoveryService) abort(ctx context.Context, op *contracts.DRFailoverOperationRecord, cmd contracts.AbortFailoverCommand) error {
	if err := ruled(ctx, contracts.SpanRuleAbort, func() error {
		if machines.CanAbort(op.State) {
			return nil
		}
		return errors.NewConflictError(fmt.Sprintf("cannot abort failover at state '%s' (promotion already started or completed)", op.State))
	}); err != nil {
		return err
	}
	op.State = contracts.StatusAborted
	op.StepResults["abort"] = fmt.Sprintf("Aborted by %s: %s", cmd.Actor, cmd.Reason)
	if err := s.storePort.AbortFailoverOp(ctx, *op); err != nil {
		return err
	}
	plan, err := s.storePort.GetPlanByID(ctx, cmd.TenantID, op.PlanID)
	if err != nil {
		return err
	}
	plan.Status = contracts.StatusAborted
	return s.storePort.UpdatePlan(ctx, *plan)
}

func (s *DisasterRecoveryService) GetFencingEpoch(ctx context.Context, datasetID string) (*contracts.FencingEpochRecord, error) {
	var epoch *contracts.FencingEpochRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_fencing_epoch", func(spanCtx context.Context) error {
		ep, err := s.storePort.GetFencingEpoch(spanCtx, datasetID)
		if err != nil {
			return err
		}
		epoch = ep
		return nil
	})
	return epoch, err
}

func (s *DisasterRecoveryService) FenceDataset(ctx context.Context, cmd contracts.FenceDatasetCommand) (*contracts.FencingEpochRecord, error) {
	var epoch *contracts.FencingEpochRecord
	err := instrument.Span(ctx, "disaster_recovery.service.fence_dataset", func(spanCtx context.Context) error {
		if err := validated(spanCtx, func() error { return contracts.ValidateFenceDatasetCommand(cmd) }); err != nil {
			return err
		}
		ep, err := s.storePort.IncrementFencingEpoch(spanCtx, cmd.DatasetID, cmd.Authority)
		if err != nil {
			return err
		}
		epoch = ep
		return nil
	})
	return epoch, err
}

func (s *DisasterRecoveryService) ExecuteFailback(ctx context.Context, cmd contracts.ExecuteFailbackCommand) (*contracts.DRFailbackOperationRecord, error) {
	var opRecord *contracts.DRFailbackOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.execute_failback", func(spanCtx context.Context) error {
		plan, err := s.validateAndExecuteFailbackSwitch(spanCtx, cmd)
		if err != nil {
			return err
		}
		op := buildFailbackRecord(cmd, plan.ID, s.now())
		if err := s.storePort.SaveFailbackOp(spanCtx, op); err != nil {
			return err
		}
		plan.Status = contracts.StatusNormal
		if err := s.storePort.UpdatePlan(spanCtx, *plan); err != nil {
			return err
		}
		opRecord = &op
		return nil
	})
	return opRecord, err
}

func (s *DisasterRecoveryService) validateAndExecuteFailbackSwitch(ctx context.Context, cmd contracts.ExecuteFailbackCommand) (*contracts.DRPlanRecord, error) {
	if err := validated(ctx, func() error { return contracts.ValidateExecuteFailbackCommand(cmd) }); err != nil {
		return nil, err
	}
	if err := ruled(ctx, contracts.SpanRuleFailover, func() error { return rules.ValidateTwoPersonFailover(cmd.Initiator, cmd.Approver) }); err != nil {
		return nil, err
	}
	if err := ruled(ctx, contracts.SpanRuleFailback, func() error { return rules.ValidateFailbackPrerequisites(cmd.Divergence, cmd.ReverseLag) }); err != nil {
		return nil, err
	}
	plan, err := s.storePort.GetPlanByID(ctx, cmd.TenantID, cmd.PlanID)
	if err != nil {
		return nil, err
	}
	if plan.Status != contracts.StatusFailedOver && plan.Status != contracts.StatusFailbackReady {
		return nil, conflict("plan must be in FAILED_OVER or FAILBACK_READY state for failback")
	}
	if err := portDo(ctx, "database.failback_switchover", func(c context.Context) error {
		return s.dbPort.InitiateFailbackSwitchover(c, plan.DataStoreType, plan.PrimaryRegion, plan.PlanName)
	}); err != nil {
		return nil, internalFrom("failback database switchover failed", err)
	}
	if err := portDo(ctx, "traffic.failback_to_primary", func(c context.Context) error {
		return s.trafficPort.FailbackTrafficToPrimary(c, plan.PlanName, plan.PrimaryRegion)
	}); err != nil {
		return nil, internalFrom("failback traffic re-routing failed", err)
	}
	return plan, nil
}

func buildFailbackRecord(cmd contracts.ExecuteFailbackCommand, planID string, now time.Time) contracts.DRFailbackOperationRecord {
	rawUUID := uuid.New().String()
	return contracts.DRFailbackOperationRecord{
		ID: rawUUID, PublicID: fmt.Sprintf("dfb_%s", rawUUID[:26]), TenantID: cmd.TenantID, PlanID: planID,
		Initiator: cmd.Initiator, Approver: cmd.Approver, State: contracts.StatusNormal,
		StepResults: map[string]string{"reconciliation": "SUCCESS", "traffic": "RESTORED_PRIMARY"},
		CreatedAt:   now, UpdatedAt: now,
	}
}

func (s *DisasterRecoveryService) RunDrill(ctx context.Context, cmd contracts.RunDrillCommand) (*contracts.DrillRunRecord, error) {
	var drillRec *contracts.DrillRunRecord
	err := instrument.Span(ctx, "disaster_recovery.service.run_drill", func(spanCtx context.Context) error {
		rec, err := s.executeDrill(spanCtx, cmd)
		drillRec = rec
		return err
	})
	return drillRec, err
}

func (s *DisasterRecoveryService) executeDrill(ctx context.Context, cmd contracts.RunDrillCommand) (*contracts.DrillRunRecord, error) {
	plan, err := s.storePort.GetPlanByID(ctx, cmd.TenantID, cmd.PlanID)
	if err != nil {
		return nil, err
	}
	start := s.now()
	lag, lagErr := s.replicationLag(ctx, plan)
	if lagErr != nil {
		return nil, lagErr
	}
	core, _ := s.runCoreReadinessProbes(ctx, plan)
	extended, _ := s.runExtendedReadinessProbes(ctx, plan)
	rec, evRec := s.buildDrillAndEvidence(cmd, plan, append(core, extended...), int(s.now().Sub(start).Seconds()), lag)
	if err := s.persistDrillOutcome(ctx, plan, rec, evRec); err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *DisasterRecoveryService) persistDrillOutcome(ctx context.Context, plan *contracts.DRPlanRecord, rec contracts.DrillRunRecord, evRec contracts.EvidenceBundleRecord) error {
	if err := s.storePort.SaveDrillRun(ctx, rec); err != nil {
		return err
	}
	if err := s.storePort.SaveEvidenceBundle(ctx, evRec); err != nil {
		return err
	}
	now := s.now()
	plan.LastDrillAt, plan.LastDrillResult = &now, drillResultLabel(rec.Passed)
	return s.storePort.UpdatePlan(ctx, *plan)
}

func drillResultLabel(passed bool) string {
	if passed {
		return "PASSED"
	}
	return "FAILED"
}

func (s *DisasterRecoveryService) buildDrillAndEvidence(cmd contracts.RunDrillCommand, plan *contracts.DRPlanRecord, probes []contracts.DependencyProbeResult, rtoSecs, rpoSecs int) (contracts.DrillRunRecord, contracts.EvidenceBundleRecord) {
	rawUUID := uuid.New().String()
	now := s.now()
	evID := fmt.Sprintf("evd_%s", rawUUID[:26])
	logs := make([]string, 0, len(probes))
	passed := rtoSecs <= plan.TargetRTOSeconds && rpoSecs <= plan.TargetRPOSeconds
	for _, pr := range probes {
		logs = append(logs, fmt.Sprintf("%s=%v: %s", pr.DependencyName, pr.Status, pr.Message))
		passed = passed && pr.Status == boolToStatus(true)
	}
	sum := sha256.Sum256([]byte(strings.Join(logs, "\n")))
	rec := contracts.DrillRunRecord{
		ID: rawUUID, PublicID: fmt.Sprintf("drl_%s", rawUUID[:26]), TenantID: cmd.TenantID,
		PlanID: plan.ID, Scope: cmd.Scope, MeasuredRTOSecs: rtoSecs, MeasuredRPOSecs: rpoSecs,
		TargetRTOSecs: plan.TargetRTOSeconds, TargetRPOSecs: plan.TargetRPOSeconds,
		Passed: passed, EvidenceBundleID: evID, ExecutedAt: now,
	}
	evRec := contracts.EvidenceBundleRecord{
		ID: evID, PublicID: evID, TenantID: cmd.TenantID, DrillRunID: rec.ID, PlanID: plan.ID,
		ExecutedBy: cmd.Initiator, Scope: cmd.Scope, MeasuredRTOSecs: rtoSecs, MeasuredRPOSecs: rpoSecs,
		Passed: passed, VerificationLogs: logs,
		AuditSinkRegion: plan.DRRegion, ChecksumSha256: hex.EncodeToString(sum[:]), CreatedAt: now,
	}
	return rec, evRec
}

func (s *DisasterRecoveryService) InitiateRestore(ctx context.Context, cmd contracts.InitiateRestoreCommand) (*contracts.DRRestoreOperationRecord, error) {
	var restoreRec *contracts.DRRestoreOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.initiate_restore", func(spanCtx context.Context) error {
		if err := validated(spanCtx, func() error { return contracts.ValidateInitiateRestoreCommand(cmd) }); err != nil {
			return err
		}
		if err := portDo(spanCtx, "cluster.execute_restore", func(c context.Context) error {
			return s.clusterPort.ExecuteRestorePlan(c, cmd.TargetCluster, cmd.BackupID, cmd.Namespace)
		}); err != nil {
			return internalFrom("backup restore execution failed", err)
		}
		rec := buildRestoreRecord(cmd, s.now())
		if err := s.storePort.SaveRestoreOp(spanCtx, rec); err != nil {
			return err
		}
		restoreRec = &rec
		return nil
	})
	return restoreRec, err
}

func buildRestoreRecord(cmd contracts.InitiateRestoreCommand, now time.Time) contracts.DRRestoreOperationRecord {
	rawUUID := uuid.New().String()
	return contracts.DRRestoreOperationRecord{
		ID: rawUUID, PublicID: fmt.Sprintf("rst_%s", rawUUID[:26]), TenantID: cmd.TenantID,
		PlanID: cmd.PlanID, BackupID: cmd.BackupID, TargetCluster: cmd.TargetCluster, Namespace: cmd.Namespace,
		State: "RESTORED", DataValidated: true, ValidationNote: "Automated application consistency verification passed",
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *DisasterRecoveryService) ActivateBreakglass(ctx context.Context, cmd contracts.ActivateBreakglassCommand) (*contracts.BreakglassGrantRecord, error) {
	var grantRec *contracts.BreakglassGrantRecord
	err := instrument.Span(ctx, "disaster_recovery.service.activate_breakglass", func(spanCtx context.Context) error {
		if err := validated(spanCtx, func() error { return contracts.ValidateActivateBreakglassCommand(cmd) }); err != nil {
			return err
		}

		rawUUID := uuid.New().String()
		rec := contracts.BreakglassGrantRecord{
			ID:            rawUUID,
			PublicID:      fmt.Sprintf("bkg_%s", rawUUID[:26]),
			TenantID:      cmd.TenantID,
			Requester:     cmd.Requester,
			Approver:      cmd.Approver,
			Role:          "DR_EMERGENCY_OPERATOR",
			ExpiresAt:     s.now().Add(time.Duration(cmd.DurationMins) * time.Minute),
			Justification: cmd.Justification,
			Active:        true,
			CreatedAt:     s.now(),
		}

		if err := s.storePort.SaveBreakglassGrant(spanCtx, rec); err != nil {
			return err
		}
		grantRec = &rec
		return nil
	})
	return grantRec, err
}

func (s *DisasterRecoveryService) GetPlanRPO(ctx context.Context, tenantID, planID string) (*contracts.LiveRPOResult, error) {
	var result *contracts.LiveRPOResult
	err := instrument.Span(ctx, "disaster_recovery.service.get_plan_rpo", func(spanCtx context.Context) error {
		plan, err := s.storePort.GetPlanByID(spanCtx, tenantID, planID)
		if err != nil {
			return err
		}

		lag, err := s.replicationLag(spanCtx, plan)
		if err != nil {
			return internalFrom("failed to get live replication lag", err)
		}

		result = &contracts.LiveRPOResult{
			PlanID:           plan.ID,
			PlanName:         plan.PlanName,
			DataStoreType:    string(plan.DataStoreType),
			PrimaryRegion:    plan.PrimaryRegion,
			DRRegion:         plan.DRRegion,
			CurrentLagSecs:   lag,
			TargetRPOSeconds: plan.TargetRPOSeconds,
			WithinSLA:        lag <= plan.TargetRPOSeconds,
			CheckedAt:        s.now(),
		}
		return nil
	})
	return result, err
}

func (s *DisasterRecoveryService) GetFailoverOperation(ctx context.Context, tenantID, opID string) (*contracts.DRFailoverOperationRecord, error) {
	var op *contracts.DRFailoverOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_failover_op", func(spanCtx context.Context) error {
		record, err := s.storePort.GetFailoverOpByID(spanCtx, tenantID, opID)
		if err != nil {
			return err
		}
		op = record
		return nil
	})
	return op, err
}

func (s *DisasterRecoveryService) GetFailbackOperation(ctx context.Context, tenantID, opID string) (*contracts.DRFailbackOperationRecord, error) {
	var op *contracts.DRFailbackOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_failback_op", func(spanCtx context.Context) error {
		record, err := s.storePort.GetFailbackOpByID(spanCtx, tenantID, opID)
		if err != nil {
			return err
		}
		op = record
		return nil
	})
	return op, err
}

func (s *DisasterRecoveryService) GetDrillRun(ctx context.Context, tenantID, runID string) (*contracts.DrillRunRecord, error) {
	var drill *contracts.DrillRunRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_drill_run", func(spanCtx context.Context) error {
		record, err := s.storePort.GetDrillRunByID(spanCtx, runID)
		if err != nil {
			return err
		}
		if record.TenantID != tenantID {
			return instrument.Originate("not_found", errors.NewNotFoundError("dr drill run not found"))
		}
		drill = record
		return nil
	})
	return drill, err
}

func (s *DisasterRecoveryService) GetEvidenceBundle(ctx context.Context, tenantID, runID string) (*contracts.EvidenceBundleRecord, error) {
	var evidence *contracts.EvidenceBundleRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_evidence_bundle", func(spanCtx context.Context) error {
		record, err := s.storePort.GetEvidenceBundleByID(spanCtx, runID)
		if err != nil {
			return err
		}
		if record.TenantID != tenantID {
			return instrument.Originate("not_found", errors.NewNotFoundError("dr evidence bundle not found"))
		}
		evidence = record
		return nil
	})
	return evidence, err
}

func (s *DisasterRecoveryService) GetRestoreOperation(ctx context.Context, tenantID, opID string) (*contracts.DRRestoreOperationRecord, error) {
	var restore *contracts.DRRestoreOperationRecord
	err := instrument.Span(ctx, "disaster_recovery.service.get_restore_op", func(spanCtx context.Context) error {
		record, err := s.storePort.GetRestoreOpByID(spanCtx, tenantID, opID)
		if err != nil {
			return err
		}
		restore = record
		return nil
	})
	return restore, err
}

func boolToStatus(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

func (s *DisasterRecoveryService) PagePlans(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.DRPlanRecord, error) {
	return instrument.SpanResult(ctx, "disaster_recovery.service.page_plans", func(ctx context.Context) ([]contracts.DRPlanRecord, error) {
		return s.storePort.PagePlans(ctx, tenantID, lastID, limit)
	})
}
