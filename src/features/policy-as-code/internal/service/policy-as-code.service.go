/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE DOMAIN SERVICE

1. Architecture Role:
  - Step 06 Service Orchestrator: Coordinates policy definitions, lifecycle FSM transitions, admission evaluation, and continuous inventory audit scans.
  - Enforces OpenTelemetry child spans for all domain workflows (Tier-3 spans under "policy.service.*").
  - Interacts strictly with outbound abstract port ports.PolicyRepositoryPort.
  - Storage-enforced invariant: Promotion to DENY validates active violations from database before transition.
  - Zero inline comments inside method bodies; strictly typed domain returns.
*/
package service

import (
	"context"
	"encoding/json"
	stdErrors "errors"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type PolicyAsCodeService struct {
	repo    ports.PolicyRepositoryPort
	clock   kernel.Clock
	tfpPlan ports.TerraformPlanPort
	tfpRepo ports.TFPCheckRepositoryPort
}

func NewPolicyAsCodeService(repo ports.PolicyRepositoryPort) *PolicyAsCodeService {
	return &PolicyAsCodeService{
		repo:  repo,
		clock: contracts.DefaultClock(),
	}
}

func (s *PolicyAsCodeService) WithClock(clock kernel.Clock) *PolicyAsCodeService {
	if clock != nil {
		s.clock = clock
	}
	return s
}

func (s *PolicyAsCodeService) GetActiveExceptionForWorkload(ctx context.Context, tenantID, namespace, workloadName string) (*contracts.PolicyExceptionRecord, error) {
	return instrument.SpanResultWithDepth(ctx, contracts.SpanServiceGetActiveException, instrument.D1, func(ctx context.Context) (*contracts.PolicyExceptionRecord, error) {
		return s.findActiveException(ctx, tenantID, namespace, workloadName)
	}, attribute.String("tenant.id", tenantID))
}

func (s *PolicyAsCodeService) findActiveException(ctx context.Context, tenantID, namespace, workloadName string) (*contracts.PolicyExceptionRecord, error) {
	if s.repo == nil {
		return nil, nil
	}
	exceptions, err := s.repo.GetActiveExceptionsForWorkload(ctx, tenantID, namespace, workloadName)
	if err != nil || len(exceptions) == 0 {
		return nil, err
	}
	matched := exceptions[0]
	return &matched, nil
}

func (s *PolicyAsCodeService) CreatePolicy(ctx context.Context, p contracts.PolicyRecord) (*contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.create_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
		if err := instrument.SpanWithDepth(ctx, contracts.SpanRulesCELExpression, instrument.D2, func(ctx context.Context) error {
			err := rules.ValidateCELRuleExpression(p.RuleExpression)
			instrument.AddEvent(ctx, contracts.EventValidationResult, decisionAttrs("cel_rule_expression", err)...)
			return err
		}); err != nil {
			return nil, err
		}
		prepared := prepareNewPolicy(p, s.clock.Now().UTC())
		if err := prepared.Validate(); err != nil {
			return nil, err
		}
		if err := s.repo.SavePolicy(ctx, prepared); err != nil {
			return nil, err
		}
		return &prepared, nil
	}, attribute.String("policy.external_id", p.ExternalID), attribute.String("tenant.id", p.TenantID))
}

func prepareNewPolicy(p contracts.PolicyRecord, now contracts.Instant) contracts.PolicyRecord {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	if p.PublicID == "" {
		p.PublicID = "pol_" + uuid.New().String()[:12]
	}
	if p.CorrelationID == "" {
		p.CorrelationID = uuid.New().String()
	}
	if p.Source == "" {
		p.Source = contracts.PolicySourceAPI
	}
	if p.LifecycleState == "" {
		p.LifecycleState = contracts.LifecycleDraft
	}
	p.CreatedAt = now
	p.UpdatedAt = now
	p.Version = 1
	return p
}

func (s *PolicyAsCodeService) GetPolicy(ctx context.Context, tenantID string, id string) (*contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.get_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
		if tenantID == "" || id == "" {
			return nil, errors.NewValidationError("tenantId and id are required")
		}
		return s.repo.GetPolicyByID(ctx, tenantID, id)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", id))
}

// PolicyPatch holds the fields PATCH may change; nil leaves a field as it is.
type PolicyPatch struct {
	Name        *string                   `json:"name"`
	Description *string                   `json:"description"`
	Severity    *contracts.PolicySeverity `json:"severity"`

	AppliesToProviders *[]string        `json:"appliesToProviders"`
	AppliesToTiers     *[]string        `json:"appliesToTiers"`
	Rule               *json.RawMessage `json:"rule"`
}

func (patch PolicyPatch) apply(current *contracts.PolicyRecord) {
	if patch.Name != nil {
		current.Name = *patch.Name
	}
	if patch.Description != nil {
		current.Description = *patch.Description
	}
	if patch.Severity != nil {
		current.Severity = *patch.Severity
	}
	if patch.AppliesToProviders != nil {
		current.AppliesToProviders = *patch.AppliesToProviders
	}
	if patch.AppliesToTiers != nil {
		current.AppliesToTiers = *patch.AppliesToTiers
	}
	if patch.Rule != nil {
		current.Rule = *patch.Rule
	}
}

func (s *PolicyAsCodeService) UpdatePolicy(ctx context.Context, tenantID, id string, expectedVersion int64, patch PolicyPatch) (*contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.update_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
		current, err := s.GetPolicy(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if int64(current.Version) != expectedVersion {
			return nil, errors.NewPreconditionFailedError("policy changed since it was read")
		}
		patch.apply(current)
		if err := s.repo.UpdatePolicy(ctx, *current, expectedVersion); err != nil {
			return nil, err
		}
		return s.repo.GetPolicyByID(ctx, tenantID, id)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", id))
}

func (s *PolicyAsCodeService) ListPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.list", func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.repo.ListPolicies(ctx, tenantID)
	}, attribute.String("tenant.id", tenantID))
}

func (s *PolicyAsCodeService) ListActivePolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.list_active", func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.repo.ListActiveCELPolicies(ctx, tenantID)
	}, attribute.String("tenant.id", tenantID))
}

func (s *PolicyAsCodeService) TransitionPolicyLifecycle(
	ctx context.Context,
	tenantID string,
	policyID string,
	event machines.PolicyLifecycleEvent,
	activeViolations int,
) (*contracts.PolicyRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.transition_lifecycle", func(ctx context.Context) (*contracts.PolicyRecord, error) {
		return s.executeLifecycleTransition(ctx, tenantID, policyID, event, activeViolations)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", policyID), attribute.String("event", string(event)))
}

func (s *PolicyAsCodeService) executeLifecycleTransition(
	ctx context.Context,
	tenantID string,
	policyID string,
	event machines.PolicyLifecycleEvent,
	activeViolations int,
) (*contracts.PolicyRecord, error) {
	current, err := s.repo.GetPolicyByID(ctx, tenantID, policyID)
	if err != nil {
		return nil, err
	}
	if event == machines.EventPromoteToDeny {
		if activeViolations, err = s.promotionViolations(ctx, tenantID, policyID, activeViolations); err != nil {
			return nil, err
		}
	}
	nextState, err := transitionState(ctx, *current, event, activeViolations)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdatePolicyLifecycle(ctx, tenantID, policyID, nextState, current.Version); err != nil {
		return nil, err
	}
	current.LifecycleState = nextState
	current.Version++
	current.UpdatedAt = s.clock.Now().UTC()
	return current, nil
}

func (s *PolicyAsCodeService) promotionViolations(ctx context.Context, tenantID, policyID string, reported int) (int, error) {
	running, err := s.repo.CountActiveViolationsByPolicy(ctx, tenantID, policyID)
	if err != nil || running == 0 {
		return reported, err
	}
	return running, nil
}

func transitionState(ctx context.Context, current contracts.PolicyRecord, event machines.PolicyLifecycleEvent, activeViolations int) (contracts.PolicyLifecycleState, error) {
	return instrument.SpanResultWithDepth(ctx, contracts.SpanMachineTransition, instrument.D2, func(ctx context.Context) (contracts.PolicyLifecycleState, error) {
		next, err := machines.TransitionPolicyLifecycle(current.LifecycleState, event, activeViolations)
		instrument.AddEvent(ctx, contracts.EventStateTransition,
			attribute.String("from", string(current.LifecycleState)), attribute.String("to", string(next)),
			attribute.String("event", string(event)), attribute.Bool("guard.passed", err == nil),
			attribute.Int("version.before", int(current.Version)))
		return next, err
	}, attribute.String("state.from", string(current.LifecycleState)), attribute.String("event", string(event)))
}

func decisionAttrs(table string, err error) []attribute.KeyValue {
	decision := "allow"
	if err != nil {
		decision = "deny"
	}
	return []attribute.KeyValue{attribute.String("rule.table", table), attribute.String("decision", decision)}
}

func recovered(ctx context.Context, kind string, err error) {
	attrs := []attribute.KeyValue{attribute.String("recovery.kind", kind)}
	var origin interface{ OriginSpanID() string }
	if stdErrors.As(err, &origin) {
		attrs = append(attrs, attribute.String("app.error.origin_span_id", origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, contracts.EventErrorRecovered, attrs...)
}

func (s *PolicyAsCodeService) RequestException(ctx context.Context, exc contracts.PolicyExceptionRecord) (*contracts.PolicyExceptionRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.request_exception", func(ctx context.Context) (*contracts.PolicyExceptionRecord, error) {
		return s.executeExceptionRequest(ctx, exc)
	}, attribute.String("tenant.id", exc.TenantID), attribute.String("policy.id", exc.PolicyID), attribute.String("workload.id", exc.WorkloadID))
}

func (s *PolicyAsCodeService) executeExceptionRequest(ctx context.Context, exc contracts.PolicyExceptionRecord) (*contracts.PolicyExceptionRecord, error) {
	policy, err := s.repo.GetPolicyByID(ctx, exc.TenantID, exc.PolicyID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	if err := instrument.SpanWithDepth(ctx, contracts.SpanRulesExceptionEligibility, instrument.D2, func(ctx context.Context) error {
		err := rules.ValidateExceptionEligibility(*policy, exc, now)
		instrument.AddEvent(ctx, contracts.EventRuleDecision, decisionAttrs("exception_eligibility", err)...)
		return err
	}); err != nil {
		return nil, err
	}
	prepared := prepareNewException(exc, now)
	if err := prepared.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.SaveException(ctx, prepared); err != nil {
		return nil, err
	}
	return &prepared, nil
}

func prepareNewException(exc contracts.PolicyExceptionRecord, now contracts.Instant) contracts.PolicyExceptionRecord {
	if exc.ID == "" {
		exc.ID = uuid.New().String()
	}
	if exc.PublicID == "" {
		exc.PublicID = "exc_" + uuid.New().String()[:12]
	}
	if exc.CorrelationID == "" {
		exc.CorrelationID = uuid.New().String()
	}
	if exc.Status == "" {
		exc.Status = contracts.ExceptionStatusActive
	}
	exc.CreatedAt = now
	exc.UpdatedAt = now
	exc.Version = 1
	return exc
}

func (s *PolicyAsCodeService) EvaluateAdmission(ctx context.Context, input workflows.AdmissionEvaluationInput) (workflows.AdmissionVerdict, error) {
	return instrument.SpanResult(ctx, "policy.service.evaluate_admission", func(ctx context.Context) (workflows.AdmissionVerdict, error) {
		if input.TenantID == "" {
			return workflows.AdmissionVerdict{}, errors.NewValidationError("tenantId is required")
		}
		enriched, err := s.populateAdmissionContext(ctx, input)
		if err != nil {
			return workflows.AdmissionVerdict{}, err
		}
		verdict, err := instrument.SpanResultWithDepth(ctx, contracts.SpanWorkflowAdmission, instrument.D2, func(ctx context.Context) (workflows.AdmissionVerdict, error) {
			out := workflows.ExecuteAdmissionEvaluation(enriched)
			instrument.AddEvent(ctx, contracts.EventWorkflowStep, attribute.String("step.id", "admission_evaluation"), attribute.Bool("outcome.allowed", out.Allowed))
			return out, nil
		})
		if err != nil {
			return workflows.AdmissionVerdict{}, err
		}
		s.persistAdmissionViolations(ctx, enriched, verdict)
		return verdict, nil
	}, attribute.String("tenant.id", input.TenantID), attribute.String("workload.id", input.WorkloadID), attribute.String("namespace", input.Namespace))
}

func (s *PolicyAsCodeService) populateAdmissionContext(ctx context.Context, input workflows.AdmissionEvaluationInput) (workflows.AdmissionEvaluationInput, error) {
	if s.repo != nil {
		s.reconcileBeforeEvaluation(ctx, input.TenantID)
		if len(input.Policies) == 0 {
			policies, err := s.repo.ListActiveCELPolicies(ctx, input.TenantID)
			if err != nil {
				return input, err
			}
			input.Policies = policies
		}
		if len(input.Exceptions) == 0 && input.WorkloadID != "" {
			exceptions, err := s.repo.GetActiveExceptionsForWorkload(ctx, input.TenantID, input.Namespace, input.WorkloadID)
			if err != nil {
				recovered(ctx, "evaluate_without_exceptions", err)
			}
			input.Exceptions = exceptions
		}
	}
	if input.Timestamp.IsZero() {
		input.Timestamp = s.clock.Now().UTC()
	}
	return input, nil
}

func (s *PolicyAsCodeService) reconcileBeforeEvaluation(ctx context.Context, tenantID string) {
	if _, err := s.repo.ReconcileExpiredExceptions(ctx, tenantID, s.clock.Now().UTC()); err != nil {
		recovered(ctx, "skip_exception_reconcile", err)
	}
}

func (s *PolicyAsCodeService) persistAdmissionViolations(ctx context.Context, input workflows.AdmissionEvaluationInput, verdict workflows.AdmissionVerdict) {
	if (s.repo == nil) || (len(verdict.Violations) == 0) {
		return
	}
	for _, v := range verdict.Violations {
		s.persistViolationIfRegistered(ctx, violationSpec{
			tenantID: input.TenantID, source: "ADMISSION", workloadID: input.WorkloadID,
			namespace: input.Namespace, policyID: v.PolicyID, externalID: v.ExternalID,
			severity: v.Severity, enforcement: v.Enforcement, message: v.Message,
			detectionPair: v.DetectionPair, timestamp: input.Timestamp,
		})
	}
}

func (s *PolicyAsCodeService) ListActiveViolations(ctx context.Context, tenantID, policyID string) ([]contracts.PolicyViolationRecord, error) {
	return instrument.SpanResult(ctx, "policy.service.list_active_violations", func(ctx context.Context) ([]contracts.PolicyViolationRecord, error) {
		if tenantID == "" || policyID == "" {
			return nil, errors.NewValidationError("tenantId and policyId are required")
		}
		return s.repo.ListActiveViolationsByPolicy(ctx, tenantID, policyID)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", policyID))
}

func (s *PolicyAsCodeService) CountActiveViolations(ctx context.Context, tenantID, policyID string) (int, error) {
	return instrument.SpanResult(ctx, "policy.service.count_active_violations", func(ctx context.Context) (int, error) {
		if tenantID == "" || policyID == "" {
			return 0, errors.NewValidationError("tenantId and policyId are required")
		}
		return s.repo.CountActiveViolationsByPolicy(ctx, tenantID, policyID)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", policyID))
}

func (s *PolicyAsCodeService) ResolveViolation(ctx context.Context, tenantID, violationID string, version int64) error {
	_, err := instrument.SpanResult(ctx, "policy.service.resolve_violation", func(ctx context.Context) (struct{}, error) {
		if tenantID == "" || violationID == "" {
			return struct{}{}, errors.NewValidationError("tenantId and violationId are required")
		}
		return struct{}{}, s.repo.ResolveViolation(ctx, tenantID, violationID, version)
	}, attribute.String("tenant.id", tenantID), attribute.String("violation.id", violationID))
	return err
}

func (s *PolicyAsCodeService) ExecuteAuditScan(ctx context.Context, input workflows.AuditScanInput) (*workflows.AuditScanReport, error) {
	return instrument.SpanResult(ctx, "policy.service.execute_audit_scan", func(ctx context.Context) (*workflows.AuditScanReport, error) {
		if input.TenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		start := s.clock.Now()
		enriched, err := s.populateAuditScanContext(ctx, input)
		if err != nil {
			return nil, err
		}
		report, err := instrument.SpanResultWithDepth(ctx, contracts.SpanWorkflowAuditScan, instrument.D2, func(ctx context.Context) (workflows.AuditScanReport, error) {
			out := workflows.ExecuteAuditScan(enriched)
			instrument.AddEvent(ctx, contracts.EventWorkflowStep, attribute.String("step.id", "audit_scan"), attribute.Int("outcome.findings", len(out.Findings)))
			return out, nil
		})
		if err != nil {
			return nil, err
		}
		report.DurationMs = s.clock.Now().Sub(start).Milliseconds()
		s.persistAuditFindings(ctx, enriched, report)
		return &report, nil
	}, attribute.String("tenant.id", input.TenantID), attribute.Int("workloads.count", len(input.Workloads)))
}

func (s *PolicyAsCodeService) populateAuditScanContext(ctx context.Context, input workflows.AuditScanInput) (workflows.AuditScanInput, error) {
	if s.repo != nil {
		s.reconcileBeforeEvaluation(ctx, input.TenantID)
		if len(input.Policies) == 0 {
			policies, err := s.repo.ListActiveCELPolicies(ctx, input.TenantID)
			if err != nil {
				return input, err
			}
			input.Policies = policies
		}
		if len(input.Exceptions) == 0 {
			input.Exceptions = s.loadWorkloadExceptions(ctx, input.TenantID, input.Workloads)
		}
	}
	if input.Timestamp.IsZero() {
		input.Timestamp = s.clock.Now().UTC()
	}
	return input, nil
}

func (s *PolicyAsCodeService) loadWorkloadExceptions(ctx context.Context, tenantID string, workloads []workflows.WorkloadManifest) []contracts.PolicyExceptionRecord {
	var all []contracts.PolicyExceptionRecord
	for _, w := range workloads {
		if w.WorkloadID == "" {
			continue
		}
		excs, err := s.repo.GetActiveExceptionsForWorkload(ctx, tenantID, w.Namespace, w.WorkloadID)
		if err != nil {
			recovered(ctx, "scan_without_exceptions", err)
			continue
		}
		all = append(all, excs...)
	}
	return all
}

func (s *PolicyAsCodeService) persistAuditFindings(ctx context.Context, input workflows.AuditScanInput, report workflows.AuditScanReport) {
	if (s.repo == nil) || (len(report.Findings) == 0) {
		return
	}
	for _, f := range report.Findings {
		s.persistViolationIfRegistered(ctx, violationSpec{
			tenantID: input.TenantID, source: "AUDIT_SCAN", workloadID: f.WorkloadID,
			namespace: f.Namespace, policyID: f.PolicyID, externalID: f.ExternalID,
			severity: f.Severity, enforcement: f.Enforcement, message: f.Message,
			detectionPair: f.DetectionPair, timestamp: input.Timestamp,
		})
	}
}

type violationSpec struct {
	tenantID      string
	source        string
	workloadID    string
	namespace     string
	policyID      string
	externalID    string
	severity      contracts.PolicySeverity
	enforcement   contracts.EnforcementPoint
	message       string
	detectionPair string
	timestamp     contracts.Instant
}

func (s *PolicyAsCodeService) persistViolationIfRegistered(ctx context.Context, spec violationSpec) {
	if spec.policyID == "" {
		return
	}
	existingPol, err := s.repo.GetPolicyByID(ctx, spec.tenantID, spec.policyID)
	if err != nil {
		recovered(ctx, "skip_violation_unresolved_policy", err)
		return
	}
	if existingPol == nil {
		return
	}
	if err := s.repo.SaveViolation(ctx, buildViolationRecord(spec)); err != nil {
		recovered(ctx, "skip_violation_persist", err)
	}
}

func buildViolationRecord(spec violationSpec) contracts.PolicyViolationRecord {
	return contracts.PolicyViolationRecord{
		ID:               uuid.New().String(),
		PublicID:         "viol_" + uuid.New().String()[:12],
		TenantID:         spec.tenantID,
		PolicyID:         spec.policyID,
		Source:           spec.source,
		ExternalID:       fmt.Sprintf("%s:%s", spec.externalID, spec.workloadID),
		CorrelationID:    uuid.New().String(),
		WorkloadID:       spec.workloadID,
		Namespace:        spec.namespace,
		Severity:         spec.severity,
		EnforcementPoint: spec.enforcement,
		Status:           contracts.ViolationStatusActive,
		Message:          spec.message,
		DetectionPair:    spec.detectionPair,
		Version:          1,
		CreatedAt:        spec.timestamp,
		UpdatedAt:        spec.timestamp,
	}
}

func (s *PolicyAsCodeService) ReconcileExpiredExceptions(ctx context.Context, tenantID string) (int, error) {
	return instrument.SpanResult(ctx, "policy.service.reconcile_expired_exceptions", func(ctx context.Context) (int, error) {
		if tenantID == "" {
			return 0, errors.NewValidationError("tenantId is required")
		}
		return s.repo.ReconcileExpiredExceptions(ctx, tenantID, s.clock.Now().UTC())
	}, attribute.String("tenant.id", tenantID))
}
