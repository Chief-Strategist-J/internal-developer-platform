// Package service provides the pure domain orchestrator for Kubernetes Workload Provisioning.
//
// Architectural Blueprint:
// - Step 06 Service: Coordinates business rules, state machines, workflows, and abstract ports.
// - Enforces OpenTelemetry child tracing, tenant isolation, and Inversion of Control.
// - Depends strictly on abstract outbound ports (WorkloadStorePort, K8sClientPort, GitOpsDeliveryPort, KmsEncryptionPort).
// - Zero inline comments inside method bodies; execution is traced and returns typed errors.
package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/machines"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/workflows"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	AttrAdmissionExceptionApplied = "admission.exception_applied"
	AttrAdmissionExceptionID      = "admission.exception_id"
)

type WorkloadProvisioningService struct {
	store          ports.WorkloadStorePort
	k8sClient      ports.K8sClientPort
	policyGuard    ports.PolicyExceptionGuardPort
	regimeGuard    ports.RegimeGuardPort
	gitopsDelivery ports.GitOpsDeliveryPort
	kmsPort        ports.KmsEncryptionPort
	asyncDriftPort ports.AsyncJobDriftPort
	imageSecGuard  ports.ImageSecurityGuardPort
	identityGuard  ports.IdentityGuardPort
	now            func() time.Time
}

type asyncJobAuthContextKey struct{}

type AsyncJobAuthContext struct {
	SubjectID    string
	JTI          string
	QueueLatency time.Duration
}

func WithAsyncJobAuthContext(ctx context.Context, meta AsyncJobAuthContext) context.Context {
	return context.WithValue(ctx, asyncJobAuthContextKey{}, meta)
}

func NewWorkloadProvisioningService(store ports.WorkloadStorePort, k8sClient ports.K8sClientPort, policyGuard ...ports.PolicyExceptionGuardPort) *WorkloadProvisioningService {
	var pg ports.PolicyExceptionGuardPort
	if len(policyGuard) > 0 {
		pg = policyGuard[0]
	}
	return &WorkloadProvisioningService{
		store:       store,
		k8sClient:   k8sClient,
		policyGuard: pg,
	}
}

func (s *WorkloadProvisioningService) WithRegimeGuard(regimeGuard ports.RegimeGuardPort) *WorkloadProvisioningService {
	s.regimeGuard = regimeGuard
	return s
}

func (s *WorkloadProvisioningService) WithPolicyGuard(policyGuard ports.PolicyExceptionGuardPort) *WorkloadProvisioningService {
	s.policyGuard = policyGuard
	return s
}

func (s *WorkloadProvisioningService) WithImageSecurityGuard(guard ports.ImageSecurityGuardPort) *WorkloadProvisioningService {
	s.imageSecGuard = guard
	return s
}

func (s *WorkloadProvisioningService) WithIdentityGuard(guard ports.IdentityGuardPort) *WorkloadProvisioningService {
	s.identityGuard = guard
	return s
}

func (s *WorkloadProvisioningService) WithKMSPort(kmsPort ports.KmsEncryptionPort) *WorkloadProvisioningService {
	s.kmsPort = kmsPort
	return s
}

func (s *WorkloadProvisioningService) WithGitOpsDelivery(gitopsDelivery ports.GitOpsDeliveryPort) *WorkloadProvisioningService {
	s.gitopsDelivery = gitopsDelivery
	return s
}

func (s *WorkloadProvisioningService) WithAsyncDriftPort(asyncDriftPort ports.AsyncJobDriftPort) *WorkloadProvisioningService {
	s.asyncDriftPort = asyncDriftPort
	return s
}

func (s *WorkloadProvisioningService) WithClock(now func() time.Time) *WorkloadProvisioningService {
	s.now = now
	return s
}

func (s *WorkloadProvisioningService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Time{}
}

func NewService(store ports.WorkloadStorePort, k8sClient ports.K8sClientPort, policyGuard ...ports.PolicyExceptionGuardPort) *WorkloadProvisioningService {
	return NewWorkloadProvisioningService(store, k8sClient, policyGuard...)
}

func (s *WorkloadProvisioningService) checkIdempotencyReplay(ctx context.Context, cmd contracts.WorkloadProvisionCommand) (*contracts.WorkloadProvisionResult, error) {
	existing, err := s.store.GetByIdempotencyKey(ctx, cmd.TenantID, cmd.IdempotencyKey)
	if err != nil || existing == nil {
		return nil, err
	}
	var bundle contracts.ManifestBundle
	if applied, bErr := s.k8sClient.GetAppliedManifests(ctx, existing.Namespace, existing.WorkloadName); bErr != nil {
		recovered(ctx, contracts.RecoveryReplayManifests, bErr)
	} else if applied != nil {
		bundle = *applied
	}
	return &contracts.WorkloadProvisionResult{
		Provision:               *existing,
		InjectedSecurityContext: true,
		InjectedProbes:          true,
		PDBCreated:              existing.Replicas >= 2,
		Manifests:               bundle,
		Admission: contracts.AdmissionReport{
			Admitted:   true,
			Violations: nil,
		},
		Message: "idempotent replay",
	}, nil
}

func (s *WorkloadProvisioningService) verifyQuotaHeadroom(ctx context.Context, cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations) error {
	return instrument.Span(ctx, "kubernetes.workload.verify_quota_headroom", func(ctx context.Context) error {
		quota, err := s.k8sClient.GetNamespaceQuota(ctx, cmd.Namespace)
		if err != nil {
			return err
		}
		if quota != nil {
			headroom := rules.EvaluateResourceQuotaSurgeHeadroom(*quota, mutations.CPURequest, mutations.MemoryRequest, cmd.Replicas, cmd.Strategy)
			if !headroom.SufficientHeadroom {
				return errors.NewConflictError("insufficient quota headroom: " + headroom.ViolationMessage)
			}
		}
		return nil
	}, attribute.String("namespace", cmd.Namespace))
}

func (s *WorkloadProvisioningService) evaluateAdmission(ctx context.Context, cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations) (contracts.AdmissionReport, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.validate_admission", func(ctx context.Context) (contracts.AdmissionReport, error) {
		report, err := rules.ValidateAdmission(cmd, mutations)
		if err == nil {
			return report, nil
		}
		if s.policyGuard != nil {
			var matching *ports.ActivePolicyException
			excErr := instrument.Span(ctx, contracts.SpanWorkloadPortPolicyGuard, func(ctx context.Context) (e error) {
				matching, e = s.policyGuard.GetActiveExceptionForWorkload(ctx, cmd.TenantID, cmd.Namespace, cmd.WorkloadName)
				return e
			})
			recovered(ctx, contracts.RecoveryPolicyException, excErr)
			if excErr == nil && matching != nil {
				return contracts.AdmissionReport{
					Admitted:         true,
					Violations:       report.Violations,
					ExceptionApplied: true,
					ExceptionID:      matching.PublicID,
					ApproverID:       matching.ApproverID,
				}, nil
			}
		}
		return report, err
	})
}

func (s *WorkloadProvisioningService) advanceStateMachine(ctx context.Context, record *contracts.WorkloadProvisionRecord) error {
	return instrument.Span(ctx, "kubernetes.workload.state_machine_transition", func(ctx context.Context) error {
		vStatus, err := transition(ctx, record.Status, machines.EventValidate)
		if err != nil {
			return err
		}
		aStatus, err := transition(ctx, vStatus, machines.EventAdmit)
		if err != nil {
			return err
		}
		pStatus, err := transition(ctx, aStatus, machines.EventApply)
		if err != nil {
			return err
		}
		record.Status = pStatus
		record.UpdatedAt = s.currentTime().UTC()
		if err := s.store.Update(ctx, *record); err != nil {
			return err
		}
		record.Version = 2
		return nil
	})
}

func (s *WorkloadProvisioningService) applyWorkloadResources(ctx context.Context, cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations, record *contracts.WorkloadProvisionRecord) error {
	return instrument.Span(ctx, "kubernetes.workload.apply_resources", func(ctx context.Context) error {
		if s.gitopsDelivery != nil {
			bundle, err := s.k8sClient.GenerateManifestBundle(ctx, cmd, mutations)
			if err != nil {
				return err
			}
			if err := s.gitopsDelivery.CommitManifestBundle(ctx, cmd.TenantID, cmd.WorkloadName, *bundle); err != nil {
				rej, tErr := transition(ctx, record.Status, machines.EventReject)
				recovered(ctx, contracts.RecoveryTransition, tErr)
				record.Status = rej
				record.Version = 2
				recovered(ctx, contracts.RecoveryRejectPersist, s.store.Update(ctx, *record))
				return errors.NewConflictError("gitops manifest commit failed: " + err.Error())
			}
			return nil
		}
		return s.applyDirectKubernetesResources(ctx, cmd, mutations, record)
	})
}

func (s *WorkloadProvisioningService) applyDirectKubernetesResources(ctx context.Context, cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations, record *contracts.WorkloadProvisionRecord) error {
	if err := s.k8sClient.ApplyDeployment(ctx, cmd, mutations); err != nil {
		rej, tErr := transition(ctx, record.Status, machines.EventReject)
		recovered(ctx, contracts.RecoveryTransition, tErr)
		record.Status = rej
		record.Version = 2
		recovered(ctx, contracts.RecoveryRejectPersist, s.store.Update(ctx, *record))
		return errors.NewConflictError("kubernetes deployment apply failed: " + err.Error())
	}
	if mutations.PDBRequired {
		if err := s.k8sClient.ApplyPDB(ctx, cmd.Namespace, cmd.WorkloadName, mutations.MinAvailable); err != nil {
			rej, tErr := transition(ctx, record.Status, machines.EventReject)
			recovered(ctx, contracts.RecoveryTransition, tErr)
			record.Status = rej
			record.Version = 2
			recovered(ctx, contracts.RecoveryRejectPersist, s.store.Update(ctx, *record))
			return errors.NewConflictError("kubernetes pdb apply failed: " + err.Error())
		}
	}
	return nil
}

func (s *WorkloadProvisioningService) observeWorkloadStatus(ctx context.Context, cmd contracts.WorkloadProvisionCommand, record *contracts.WorkloadProvisionRecord) error {
	return instrument.Span(ctx, "kubernetes.workload.observe_readiness", func(ctx context.Context) error {
		ready, readyErr := s.k8sClient.ObserveWorkloadReadiness(ctx, cmd.Namespace, cmd.WorkloadName, cmd.Replicas)
		recovered(ctx, contracts.RecoveryObserveReadiness, readyErr)
		if ready {
			if obs, err := transition(ctx, record.Status, machines.EventReplicasReady); err == nil {
				record.Status = obs
				record.UpdatedAt = s.currentTime().UTC()
				if err := s.store.Update(ctx, *record); err != nil {
					return err
				}
				record.Version = 3
				return nil
			}

		}
		return nil
	})
}

func traceStep(ctx context.Context, name string, fn func(context.Context) error) error {
	return instrument.Span(ctx, name, fn)
}

func transition(ctx context.Context, from contracts.WorkloadStatus, event machines.WorkloadEvent) (contracts.WorkloadStatus, error) {
	return instrument.SpanResult(ctx, contracts.SpanWorkloadMachineTransition, func(ctx context.Context) (contracts.WorkloadStatus, error) {
		to, err := machines.TransitionWorkloadState(from, event)
		instrument.AddEvent(ctx, contracts.EventStateTransition,
			attribute.String(contracts.AttrStateFrom, string(from)),
			attribute.String(contracts.AttrStateTo, string(to)),
			attribute.String(contracts.AttrStateEvent, string(event)))
		return to, err
	})
}

func recovered(ctx context.Context, kind string, err error) {
	if err == nil {
		return
	}
	attrs := []attribute.KeyValue{attribute.String(contracts.AttrRecoveryKind, kind)}
	var origin interface {
		error
		OriginSpanID() string
	}
	if stderrors.As(err, &origin) {
		attrs = append(attrs, attribute.String(contracts.AttrOriginSpanID, origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, contracts.EventErrorRecovered, attrs...)
}

func resolveApprovalBinding(cmd contracts.WorkloadProvisionCommand, specHash string) (string, string) {
	approved := cmd.ApprovedSpecHash
	if approved == "" {
		approved = specHash
	}
	role := cmd.ApproverRole
	if role == "" {
		role = "system-auto"
	}
	return approved, role
}

func buildInitialRecord(cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations, now time.Time) contracts.WorkloadProvisionRecord {
	strategy := cmd.Strategy
	if strategy == "" {
		strategy = contracts.StrategyCanary
	}
	specHash := contracts.ComputeWorkloadSpecHash(cmd)
	approvedHash, approverRole := resolveApprovalBinding(cmd, specHash)
	rec := contracts.WorkloadProvisionRecord{
		ID: cmd.ID, PublicID: derivePublicID(cmd.PublicID, cmd.ID), TenantID: cmd.TenantID,
		Source: deriveFallback(cmd.Source, "api"), ExternalID: deriveFallback(cmd.ExternalID, cmd.ID),
		CorrelationID: deriveCorrelationID(cmd.CorrelationID), SpecHash: specHash,
		ApprovedSpecHash: approvedHash, ApproverRole: approverRole, ImagePullPolicy: mutations.ImagePullPolicy,
		BreakglassJustification: cmd.BreakglassJustification, ServiceID: cmd.ServiceID,
		Namespace: cmd.Namespace, WorkloadName: cmd.WorkloadName,
		CPURequest: mutations.CPURequest, CPULimit: mutations.CPULimit,
		MemoryRequest: mutations.MemoryRequest, MemoryLimit: mutations.MemoryLimit,
		Replicas: cmd.Replicas, Strategy: strategy, Status: contracts.StatusSubmitted,
		IdempotencyKey: cmd.IdempotencyKey, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	applyAuditAndIncidentDefaults(&rec, cmd)
	return rec
}

func applyAuditAndIncidentDefaults(rec *contracts.WorkloadProvisionRecord, cmd contracts.WorkloadProvisionCommand) {
	tier := cmd.IncidentTier
	if tier == "" {
		tier = contracts.IncidentTier2
	}
	rec.EnableDataAccessLogs = cmd.AuditLogging.EnableDataAccessLogs
	rec.AuditDestinationBucket = cmd.AuditLogging.DestinationBucket
	rec.AuditRetentionDays = cmd.AuditLogging.RetentionDays
	rec.AuditLockedRetention = cmd.AuditLogging.LockedRetention
	rec.OnCallPager = cmd.OnCallPager
	rec.RunbookURL = cmd.RunbookURL
	rec.IncidentTier = tier
}

func deriveCorrelationID(correlationID string) string {
	if _, err := uuid.Parse(correlationID); err == nil {
		return correlationID
	}
	return uuid.New().String()
}

func derivePublicID(explicitID, fallbackID string) string {
	if explicitID != "" {
		return explicitID
	}
	clean := strings.ReplaceAll(fallbackID, "-", "")
	if len(clean) > 26 {
		clean = clean[:26]
	}
	return fmt.Sprintf("wld_%s", clean)
}

func deriveFallback(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func mergeCanaryBundle(bundle *contracts.ManifestBundle, canaryBundle *workflows.SynthesizedCanaryBundle) contracts.ManifestBundle {
	if canaryBundle == nil {
		return *bundle
	}
	bundle.RolloutYAML = canaryBundle.RolloutYAML
	bundle.AnalysisTemplateYAML = canaryBundle.AnalysisTemplateYAML
	bundle.VirtualServiceYAML = canaryBundle.VirtualServiceYAML
	bundle.DestinationRuleYAML = canaryBundle.DestinationRuleYAML
	bundle.WorkloadIdentityYAML = canaryBundle.WorkloadIdentityYAML
	bundle.DatabaseYAML = canaryBundle.DatabaseYAML
	bundle.HTTPRouteYAML = canaryBundle.HTTPRouteYAML
	bundle.BackendPolicyYAML = canaryBundle.BackendPolicyYAML
	bundle.SecurityPolicyYAML = canaryBundle.SecurityPolicyYAML
	bundle.BackupPlanYAML = canaryBundle.BackupPlanYAML
	bundle.RestorePlanYAML = canaryBundle.RestorePlanYAML
	return *bundle
}

func (s *WorkloadProvisioningService) executePipeline(ctx context.Context, cmd contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations, admissionReport contracts.AdmissionReport) (*contracts.WorkloadProvisionResult, error) {
	_, canaryBundle, err := workflows.ExecuteProvisionDAG(ctx, cmd, mutations, traceStep)
	if err != nil {
		return nil, err
	}
	record := buildInitialRecord(cmd, mutations, s.currentTime().UTC())
	if err := s.store.Save(ctx, record); err != nil {
		return nil, err
	}
	if err := s.advanceStateMachine(ctx, &record); err != nil {
		return nil, err
	}
	if err := s.applyWorkloadResources(ctx, cmd, mutations, &record); err != nil {
		return nil, err
	}
	recovered(ctx, contracts.RecoveryObserveReadiness, s.observeWorkloadStatus(ctx, cmd, &record))
	bundle, err := s.k8sClient.GenerateManifestBundle(ctx, cmd, mutations)
	if err != nil {
		return nil, err
	}
	return &contracts.WorkloadProvisionResult{
		Provision:               record,
		InjectedSecurityContext: true,
		InjectedProbes:          true,
		PDBCreated:              mutations.PDBRequired,
		Manifests:               mergeCanaryBundle(bundle, canaryBundle),
		Admission:               admissionReport,
		Message:                 "workload provisioned and admitted successfully",
	}, nil
}

func (s *WorkloadProvisioningService) ProvisionWorkload(ctx context.Context, cmd contracts.WorkloadProvisionCommand) (*contracts.WorkloadProvisionResult, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.provision", func(ctx context.Context) (*contracts.WorkloadProvisionResult, error) {
		if err := instrument.Span(ctx, contracts.SpanWorkloadValidateInputs, func(context.Context) error { return validateProvisionInputs(cmd) }); err != nil {
			return nil, err
		}
		if replay, err := s.checkIdempotencyReplay(ctx, cmd); replay != nil || err != nil {
			return replay, err
		}
		mutations, err := instrument.SpanResult(ctx, contracts.SpanWorkloadEvaluateMutations, func(context.Context) (rules.WorkloadMutations, error) {
			return rules.EvaluateWorkloadMutations(cmd), nil
		})
		if err != nil {
			return nil, err
		}
		report, err := s.runProvisionGuards(ctx, &cmd, mutations)
		if err != nil {
			return nil, err
		}
		return s.executePipeline(ctx, cmd, mutations, report)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("workload.name", cmd.WorkloadName))
}

func validateProvisionInputs(cmd contracts.WorkloadProvisionCommand) error {
	if err := contracts.ValidateWorkloadCommand(cmd); err != nil {
		return err
	}
	if err := rules.ValidateSpecApproval(cmd); err != nil {
		return err
	}
	return rules.ValidateBackupPlanRules(cmd)
}

func (s *WorkloadProvisioningService) runProvisionGuards(ctx context.Context, cmd *contracts.WorkloadProvisionCommand, mutations rules.WorkloadMutations) (contracts.AdmissionReport, error) {
	if err := s.verifyQuotaHeadroom(ctx, *cmd, mutations); err != nil {
		return contracts.AdmissionReport{}, err
	}
	report, err := s.evaluateAdmission(ctx, *cmd, mutations)
	if err != nil {
		return contracts.AdmissionReport{}, err
	}
	if err := s.validatePlatformRegime(ctx, *cmd); err != nil {
		return contracts.AdmissionReport{}, err
	}
	if err := s.validateImageSecurity(ctx, *cmd); err != nil {
		return contracts.AdmissionReport{}, err
	}
	if err := s.validateIdentityBinding(ctx, *cmd); err != nil {
		return contracts.AdmissionReport{}, err
	}
	return report, s.encryptWorkloadSecrets(ctx, cmd)
}

func (s *WorkloadProvisioningService) validateImageSecurity(ctx context.Context, cmd contracts.WorkloadProvisionCommand) error {
	if s.imageSecGuard == nil {
		return nil
	}
	repo := cmd.Image
	digest := cmd.Image
	if idx := strings.Index(cmd.Image, "@"); idx != -1 {
		repo = cmd.Image[:idx]
		digest = cmd.Image[idx+1:]
	}
	var admitted bool
	var reason string
	err := instrument.Span(ctx, contracts.SpanWorkloadPortImageSecurity, func(ctx context.Context) (e error) {
		admitted, reason, e = s.imageSecGuard.CheckImageAdmission(ctx, cmd.TenantID, cmd.Namespace, repo, digest)
		return e
	})
	if err != nil {
		return errors.NewDownstreamUnavailableError("image-security gate failed (fail-closed): " + err.Error())
	}
	if !admitted {
		return errors.NewForbiddenError("image-security admission denied: " + reason)
	}
	return nil
}

func (s *WorkloadProvisioningService) validateIdentityBinding(ctx context.Context, cmd contracts.WorkloadProvisionCommand) error {
	if s.identityGuard == nil {
		return nil
	}
	var bound bool
	var detail string
	err := instrument.Span(ctx, contracts.SpanWorkloadPortIdentity, func(ctx context.Context) (e error) {
		bound, detail, e = s.identityGuard.VerifyWorkloadIdentity(ctx, cmd.TenantID, cmd.WorkloadName, cmd.Namespace)
		return e
	})
	if err != nil {
		return errors.NewDownstreamUnavailableError("identity-integration WIF gate failed (fail-closed): " + err.Error())
	}
	if !bound {
		return errors.NewForbiddenError("identity-integration WIF binding required: " + detail)
	}
	return nil
}

func (s *WorkloadProvisioningService) validatePlatformRegime(ctx context.Context, cmd contracts.WorkloadProvisionCommand) error {
	if s.regimeGuard == nil {
		return nil
	}
	res, err := instrument.SpanResult(ctx, contracts.SpanWorkloadPortRegime, func(ctx context.Context) (ports.RegimeEvaluationResult, error) {
		return s.regimeGuard.EvaluateWorkloadRegime(ctx, ports.RegimeEvaluationRequest{
			TenantID:            cmd.TenantID,
			Namespace:           cmd.Namespace,
			AuditRetentionDays:  cmd.AuditLogging.RetentionDays,
			HasEncryptedSecrets: len(cmd.EncryptedSecrets) > 0,
			KMSKeyURI:           cmd.KMSKeyURI,
		})
	})
	if err != nil {
		return err
	}
	if !res.Allowed && len(res.Violations) > 0 {
		return errors.NewValidationError(fmt.Sprintf("platform regime policy violation: %s (%s)", res.Violations[0].Message, res.Violations[0].Rule))
	}
	return nil
}

func (s *WorkloadProvisioningService) encryptWorkloadSecrets(ctx context.Context, cmd *contracts.WorkloadProvisionCommand) error {
	if s.kmsPort == nil || len(cmd.EncryptedSecrets) == 0 {
		return nil
	}
	encrypted := make(map[string]string)
	for k, v := range cmd.EncryptedSecrets {
		ciphertext, err := instrument.SpanResult(ctx, contracts.SpanWorkloadPortKMS, func(ctx context.Context) (string, error) {
			return s.kmsPort.EncryptSecret(ctx, cmd.KMSKeyURI, []byte(v), cmd.TenantID)
		})
		if err != nil {
			return err
		}
		encrypted[k] = ciphertext
	}
	cmd.EncryptedSecrets = encrypted
	return nil
}

func (s *WorkloadProvisioningService) GetWorkload(ctx context.Context, tenantID string, id string) (*contracts.WorkloadProvisionRecord, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.get", func(ctx context.Context) (*contracts.WorkloadProvisionRecord, error) {
		if tenantID == "" || id == "" {
			return nil, errors.NewValidationError("tenantId and id are required")
		}
		return s.store.GetByID(ctx, tenantID, id)
	}, attribute.String("tenant.id", tenantID), attribute.String("workload.id", id))
}

func (s *WorkloadProvisioningService) ListWorkloads(ctx context.Context, filter contracts.FilterCriteria) ([]contracts.WorkloadProvisionRecord, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.list", func(ctx context.Context) ([]contracts.WorkloadProvisionRecord, error) {
		if filter.TenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.store.List(ctx, filter)
	}, attribute.String("tenant.id", filter.TenantID))
}

func (s *WorkloadProvisioningService) AwaitWorkloadReadiness(ctx context.Context, tenantID, id string, timeout time.Duration) (*contracts.WorkloadProvisionRecord, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.await_readiness", func(ctx context.Context) (*contracts.WorkloadProvisionRecord, error) {
		record, err := s.store.GetByID(ctx, tenantID, id)
		if err != nil || record == nil {
			return nil, errors.NewNotFoundError("workload record not found")
		}
		if err := s.verifyAsyncJobDrift(ctx, record); err != nil {
			return s.markWorkloadDegraded(ctx, record, err)
		}
		if record.Status == contracts.StatusObservedReady || record.Status == contracts.StatusActive {
			return record, nil
		}
		return s.pollWorkloadReadiness(ctx, record, timeout)
	})
}

func (s *WorkloadProvisioningService) verifyAsyncJobDrift(ctx context.Context, record *contracts.WorkloadProvisionRecord) error {
	if s.asyncDriftPort == nil {
		return nil
	}
	meta, ok := ctx.Value(asyncJobAuthContextKey{}).(AsyncJobAuthContext)
	if !ok || meta.SubjectID == "" {
		return nil
	}
	res, err := instrument.SpanResult(ctx, contracts.SpanWorkloadPortAsyncDrift, func(ctx context.Context) (ports.AsyncJobDriftResult, error) {
		return s.asyncDriftPort.EvaluateAsyncJobDrift(ctx, ports.AsyncJobDriftRequest{
			SubjectID:    meta.SubjectID,
			JTI:          meta.JTI,
			QueueLatency: meta.QueueLatency,
		})
	})
	if err != nil {
		return err
	}
	if res.Revoked || !res.Granted {
		return errors.NewForbiddenError("async workload readiness job revoked: " + res.Reason)
	}
	return nil
}

func (s *WorkloadProvisioningService) pollWorkloadReadiness(ctx context.Context, record *contracts.WorkloadProvisionRecord, timeout time.Duration) (*contracts.WorkloadProvisionRecord, error) {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		ready, readyErr := s.k8sClient.ObserveWorkloadReadiness(waitCtx, record.Namespace, record.WorkloadName, record.Replicas)
		recovered(ctx, contracts.RecoveryObserveReadiness, readyErr)
		if ready {
			return s.markWorkloadReady(ctx, record)
		}
		select {
		case <-waitCtx.Done():
			cause := waitCtx.Err()
			if ctx.Err() == nil {
				cause = errors.NewDeadlineExceededError("workload readiness timeout exceeded")
			}
			return s.markWorkloadDegraded(ctx, record, cause)
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (s *WorkloadProvisioningService) markWorkloadReady(ctx context.Context, record *contracts.WorkloadProvisionRecord) (*contracts.WorkloadProvisionRecord, error) {
	obs, err := transition(ctx, record.Status, machines.EventReplicasReady)
	if err != nil {
		return record, err
	}
	record.Status = obs
	if err := s.store.Update(ctx, *record); err != nil {
		return nil, err
	}
	record.Version++
	return record, nil
}

func (s *WorkloadProvisioningService) markWorkloadDegraded(ctx context.Context, record *contracts.WorkloadProvisionRecord, cause error) (*contracts.WorkloadProvisionRecord, error) {
	deg, err := transition(ctx, record.Status, machines.EventDegrade)
	if err != nil {
		return record, cause
	}
	record.Status = deg
	if uErr := s.store.Update(ctx, *record); uErr != nil {
		recovered(ctx, contracts.RecoveryDegradePersist, uErr)
	} else {
		record.Version++
	}
	return record, cause
}

func (s *WorkloadProvisioningService) RollbackWorkload(ctx context.Context, tenantID, workloadID, reason string) (*contracts.WorkloadProvisionRecord, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.rollback", func(ctx context.Context) (*contracts.WorkloadProvisionRecord, error) {
		record, err := s.store.GetByID(ctx, tenantID, workloadID)
		if err != nil || record == nil {
			return nil, errors.NewNotFoundError("workload record not found")
		}
		if s.gitopsDelivery != nil {
			if rErr := s.gitopsDelivery.RevertManifestBundle(ctx, tenantID, record.WorkloadName, reason); rErr != nil {
				return nil, errors.NewConflictError("gitops revert failed: " + rErr.Error())
			}
		}
		newStatus, err := transition(ctx, record.Status, machines.EventDegrade)
		if err != nil {
			return nil, err
		}
		record.Status = newStatus
		record.UpdatedAt = s.currentTime().UTC()
		if uErr := s.store.Update(ctx, *record); uErr != nil {
			return nil, uErr
		}
		record.Version++
		return record, nil
	})
}

func (s *WorkloadProvisioningService) DecommissionWorkload(ctx context.Context, cmd contracts.WorkloadDecommissionCommand) (*contracts.DecommissionExecutionResult, error) {
	return instrument.SpanResult(ctx, "kubernetes.workload.decommission", func(ctx context.Context) (*contracts.DecommissionExecutionResult, error) {
		if err := instrument.Span(ctx, contracts.SpanWorkloadValidateDecommit, func(context.Context) error { return rules.ValidateDecommissionDecision(cmd) }); err != nil {
			return nil, err
		}
		targetRecord, err := s.findDecommissionTarget(ctx, cmd)
		if err != nil {
			return nil, err
		}
		if err := s.advanceDecommissionState(ctx, targetRecord, machines.EventDecommission); err != nil {
			return nil, err
		}
		executedSteps, err := workflows.ExecuteDecommissionDAG(ctx, cmd, traceStep)
		if err != nil {
			_, tErr := transition(ctx, targetRecord.Status, machines.EventReject)
			recovered(ctx, contracts.RecoveryTransition, tErr)
			return nil, err
		}
		if err := s.advanceDecommissionState(ctx, targetRecord, machines.EventCompleteDecommission); err != nil {
			return nil, err
		}
		return &contracts.DecommissionExecutionResult{
			WorkloadName: cmd.WorkloadName, Namespace: cmd.Namespace,
			Status: targetRecord.Status, StepsExecuted: executedSteps,
			AuditRecordID: fmt.Sprintf("decomm-audit-%s", uuid.New().String()),
		}, nil
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("workload.name", cmd.WorkloadName))
}

func (s *WorkloadProvisioningService) findDecommissionTarget(ctx context.Context, cmd contracts.WorkloadDecommissionCommand) (*contracts.WorkloadProvisionRecord, error) {
	records, err := s.store.List(ctx, contracts.FilterCriteria{TenantID: cmd.TenantID, Limit: 100})
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		if r.Namespace == cmd.Namespace && r.WorkloadName == cmd.WorkloadName {
			rec := r
			return &rec, nil
		}
	}
	return nil, errors.NewNotFoundError(fmt.Sprintf("workload %s/%s not found for decommissioning", cmd.Namespace, cmd.WorkloadName))
}

func (s *WorkloadProvisioningService) advanceDecommissionState(ctx context.Context, rec *contracts.WorkloadProvisionRecord, ev machines.WorkloadEvent) error {
	next, err := transition(ctx, rec.Status, ev)
	if err != nil {
		return err
	}
	rec.Status = next
	rec.UpdatedAt = s.currentTime().UTC()
	if err := s.store.Update(ctx, *rec); err != nil {
		return err
	}
	rec.Version++
	return nil
}

func (s *WorkloadProvisioningService) RecordIncidentTimelineEvent(ctx context.Context, event contracts.IncidentTimelineEvent) error {
	return instrument.Span(ctx, "workload.service.record_timeline", func(ctx context.Context) error {
		if event.ID == "" {
			event.ID = fmt.Sprintf("inc-%s", uuid.New().String())
		}
		if event.TenantID == "" || event.WorkloadID == "" || event.EventType == "" {
			return errors.NewValidationError("tenantId, workloadId, and eventType are required").At("workloadId", "eventType")
		}
		return s.store.RecordTimelineEvent(ctx, event)
	}, attribute.String("tenant.id", event.TenantID), attribute.String("workload.id", event.WorkloadID), attribute.String("event.type", event.EventType))
}

func (s *WorkloadProvisioningService) ListIncidentTimelineEvents(ctx context.Context, tenantID string, workloadID string, limit int, afterID string) ([]contracts.IncidentTimelineEvent, error) {
	return instrument.SpanResult(ctx, "workload.service.list_timeline", func(ctx context.Context) ([]contracts.IncidentTimelineEvent, error) {
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		return s.store.ListTimelineEvents(ctx, tenantID, workloadID, limit, afterID)
	}, attribute.String("tenant.id", tenantID), attribute.String("workload.id", workloadID))
}
