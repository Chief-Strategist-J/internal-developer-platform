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
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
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
	return observability.RunTraced(ctx, "policy.service.create_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
		if err := instrument.SpanWithDepth(ctx, contracts.SpanRulesCELExpression, instrument.D2, func(context.Context) error {
			return rules.ValidateCELRuleExpression(p.RuleExpression)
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
	return observability.RunTraced(ctx, "policy.service.get_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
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
	return observability.RunTraced(ctx, "policy.service.update_policy", func(ctx context.Context) (*contracts.PolicyRecord, error) {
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
	return observability.RunTraced(ctx, "policy.service.list", func(ctx context.Context) ([]contracts.PolicyRecord, error) {
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.repo.ListPolicies(ctx, tenantID)
	}, attribute.String("tenant.id", tenantID))
}

func (s *PolicyAsCodeService) ListActivePolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	return observability.RunTraced(ctx, "policy.service.list_active", func(ctx context.Context) ([]contracts.PolicyRecord, error) {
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
	return observability.RunTraced(ctx, "policy.service.transition_lifecycle", func(ctx context.Context) (*contracts.PolicyRecord, error) {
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
	if event == machines.EventPromoteToDeny && s.repo != nil {
		if runningViolations, vErr := s.repo.CountActiveViolationsByPolicy(ctx, tenantID, policyID); vErr == nil && runningViolations > 0 {
			activeViolations = runningViolations
		}
	}
	nextState, err := instrument.SpanResultWithDepth(ctx, contracts.SpanMachineTransition, instrument.D2, func(context.Context) (contracts.PolicyLifecycleState, error) {
		return machines.TransitionPolicyLifecycle(current.LifecycleState, event, activeViolations)
	}, attribute.String("state.from", string(current.LifecycleState)), attribute.String("event", string(event)))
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

func (s *PolicyAsCodeService) RequestException(ctx context.Context, exc contracts.PolicyExceptionRecord) (*contracts.PolicyExceptionRecord, error) {
	return observability.RunTraced(ctx, "policy.service.request_exception", func(ctx context.Context) (*contracts.PolicyExceptionRecord, error) {
		return s.executeExceptionRequest(ctx, exc)
	}, attribute.String("tenant.id", exc.TenantID), attribute.String("policy.id", exc.PolicyID), attribute.String("workload.id", exc.WorkloadID))
}

func (s *PolicyAsCodeService) executeExceptionRequest(ctx context.Context, exc contracts.PolicyExceptionRecord) (*contracts.PolicyExceptionRecord, error) {
	policy, err := s.repo.GetPolicyByID(ctx, exc.TenantID, exc.PolicyID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	if err := instrument.SpanWithDepth(ctx, contracts.SpanRulesExceptionEligibility, instrument.D2, func(context.Context) error {
		return rules.ValidateExceptionEligibility(*policy, exc, now)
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
	return observability.RunTraced(ctx, "policy.service.evaluate_admission", func(ctx context.Context) (workflows.AdmissionVerdict, error) {
		if input.TenantID == "" {
			return workflows.AdmissionVerdict{}, errors.NewValidationError("tenantId is required")
		}
		enriched := s.populateAdmissionContext(ctx, input)
		verdict, err := instrument.SpanResultWithDepth(ctx, contracts.SpanWorkflowAdmission, instrument.D2, func(context.Context) (workflows.AdmissionVerdict, error) {
			return workflows.ExecuteAdmissionEvaluation(enriched), nil
		})
		if err != nil {
			return workflows.AdmissionVerdict{}, err
		}
		s.persistAdmissionViolations(ctx, enriched, verdict)
		return verdict, nil
	}, attribute.String("tenant.id", input.TenantID), attribute.String("workload.id", input.WorkloadID), attribute.String("namespace", input.Namespace))
}

func (s *PolicyAsCodeService) populateAdmissionContext(ctx context.Context, input workflows.AdmissionEvaluationInput) workflows.AdmissionEvaluationInput {
	if s.repo != nil {
		_, _ = s.repo.ReconcileExpiredExceptions(ctx, input.TenantID, s.clock.Now().UTC())
		if len(input.Policies) == 0 {
			if policies, err := s.repo.ListActiveCELPolicies(ctx, input.TenantID); err == nil {
				input.Policies = policies
			}
		}
		if len(input.Exceptions) == 0 && input.WorkloadID != "" {
			if exceptions, err := s.repo.GetActiveExceptionsForWorkload(ctx, input.TenantID, input.Namespace, input.WorkloadID); err == nil {
				input.Exceptions = exceptions
			}
		}
	}
	if input.Timestamp.IsZero() {
		input.Timestamp = s.clock.Now().UTC()
	}
	return input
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
	return observability.RunTraced(ctx, "policy.service.list_active_violations", func(ctx context.Context) ([]contracts.PolicyViolationRecord, error) {
		if tenantID == "" || policyID == "" {
			return nil, errors.NewValidationError("tenantId and policyId are required")
		}
		return s.repo.ListActiveViolationsByPolicy(ctx, tenantID, policyID)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", policyID))
}

func (s *PolicyAsCodeService) CountActiveViolations(ctx context.Context, tenantID, policyID string) (int, error) {
	return observability.RunTraced(ctx, "policy.service.count_active_violations", func(ctx context.Context) (int, error) {
		if tenantID == "" || policyID == "" {
			return 0, errors.NewValidationError("tenantId and policyId are required")
		}
		return s.repo.CountActiveViolationsByPolicy(ctx, tenantID, policyID)
	}, attribute.String("tenant.id", tenantID), attribute.String("policy.id", policyID))
}

func (s *PolicyAsCodeService) ResolveViolation(ctx context.Context, tenantID, violationID string, version int64) error {
	_, err := observability.RunTraced(ctx, "policy.service.resolve_violation", func(ctx context.Context) (struct{}, error) {
		if tenantID == "" || violationID == "" {
			return struct{}{}, errors.NewValidationError("tenantId and violationId are required")
		}
		return struct{}{}, s.repo.ResolveViolation(ctx, tenantID, violationID, version)
	}, attribute.String("tenant.id", tenantID), attribute.String("violation.id", violationID))
	return err
}

func (s *PolicyAsCodeService) ExecuteAuditScan(ctx context.Context, input workflows.AuditScanInput) (*workflows.AuditScanReport, error) {
	return observability.RunTraced(ctx, "policy.service.execute_audit_scan", func(ctx context.Context) (*workflows.AuditScanReport, error) {
		if input.TenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		start := s.clock.Now()
		enriched := s.populateAuditScanContext(ctx, input)
		report, err := instrument.SpanResultWithDepth(ctx, contracts.SpanWorkflowAuditScan, instrument.D2, func(context.Context) (workflows.AuditScanReport, error) {
			return workflows.ExecuteAuditScan(enriched), nil
		})
		if err != nil {
			return nil, err
		}
		report.DurationMs = s.clock.Now().Sub(start).Milliseconds()
		s.persistAuditFindings(ctx, enriched, report)
		return &report, nil
	}, attribute.String("tenant.id", input.TenantID), attribute.Int("workloads.count", len(input.Workloads)))
}

func (s *PolicyAsCodeService) populateAuditScanContext(ctx context.Context, input workflows.AuditScanInput) workflows.AuditScanInput {
	if s.repo != nil {
		_, _ = s.repo.ReconcileExpiredExceptions(ctx, input.TenantID, s.clock.Now().UTC())
		if len(input.Policies) == 0 {
			if policies, err := s.repo.ListActiveCELPolicies(ctx, input.TenantID); err == nil {
				input.Policies = policies
			}
		}
		if len(input.Exceptions) == 0 {
			input.Exceptions = s.loadWorkloadExceptions(ctx, input.TenantID, input.Workloads)
		}
	}
	if input.Timestamp.IsZero() {
		input.Timestamp = s.clock.Now().UTC()
	}
	return input
}

func (s *PolicyAsCodeService) loadWorkloadExceptions(ctx context.Context, tenantID string, workloads []workflows.WorkloadManifest) []contracts.PolicyExceptionRecord {
	var all []contracts.PolicyExceptionRecord
	for _, w := range workloads {
		if w.WorkloadID == "" {
			continue
		}
		if excs, err := s.repo.GetActiveExceptionsForWorkload(ctx, tenantID, w.Namespace, w.WorkloadID); err == nil {
			all = append(all, excs...)
		}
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
	if err != nil || existingPol == nil {
		return
	}
	if err := s.repo.SaveViolation(ctx, buildViolationRecord(spec)); err != nil {
		observability.RecordError(observability.CurrentSpan(ctx), err)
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
	return observability.RunTraced(ctx, "policy.service.reconcile_expired_exceptions", func(ctx context.Context) (int, error) {
		if tenantID == "" {
			return 0, errors.NewValidationError("tenantId is required")
		}
		return s.repo.ReconcileExpiredExceptions(ctx, tenantID, s.clock.Now().UTC())
	}, attribute.String("tenant.id", tenantID))
}
