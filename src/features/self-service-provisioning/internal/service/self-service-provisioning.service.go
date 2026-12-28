/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING SERVICE (V.3 role 06)

 1. Role:
    - Stateless orchestrator delegating cluster and cloud resource offerings to injected ports.
 2. Invariants:
    - Zero mutable state beyond injected dependencies (F-02); zero goroutines or tickers (G-11).
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

type SelfServiceProvisioningService struct {
	clusterPort           ports.ClusterProvisionerPort
	cloudResourcePort     ports.CloudResourceProvisionerPort
	ledgerPort            ports.ProvisioningLedgerPort
	reservationPort       ports.ProvisioningReservationPort
	approvalPort          ports.ProvisioningApprovalPort
	governancePort        ports.ProvisioningGovernancePort
	gcpConnections        ports.GCPConnectionPort
	gcpAllowedAPIBaseURLs []string
	gcpCredentials        ports.GCPCredentialPort
}

func NewSelfServiceProvisioningService(clusterPort ports.ClusterProvisionerPort, cloudResourcePort ports.CloudResourceProvisionerPort) *SelfServiceProvisioningService {
	return &SelfServiceProvisioningService{
		clusterPort:       clusterPort,
		cloudResourcePort: cloudResourcePort,
	}
}

func (s *SelfServiceProvisioningService) SetLedgerPort(port ports.ProvisioningLedgerPort) {
	s.ledgerPort = port
}

func (s *SelfServiceProvisioningService) SetReservationPort(port ports.ProvisioningReservationPort) {
	s.reservationPort = port
}

func (s *SelfServiceProvisioningService) SetApprovalPort(port ports.ProvisioningApprovalPort) {
	s.approvalPort = port
}

func (s *SelfServiceProvisioningService) SetGovernancePort(port ports.ProvisioningGovernancePort) {
	s.governancePort = port
}

func (s *SelfServiceProvisioningService) ProvisionCluster(ctx context.Context, spec contracts.ClusterSpec) (*contracts.ClusterRecord, error) {
	return observability.RunTraced(ctx, "self_service.service.provision_cluster", func(ctx context.Context) (*contracts.ClusterRecord, error) {
		if s.clusterPort == nil {
			err := instrument.NewError("internal", "cluster provisioner port is not configured")
			observability.GetLogger().Error(ctx, "provision cluster failed: port not configured", observability.String("error", err.Error()))
			return nil, err
		}
		return s.executeProvisionCluster(ctx, spec)
	}, attribute.String("cluster.id", spec.ClusterID), attribute.String("project.id", spec.ProjectID))
}

type provisionRef struct {
	resID    string
	intentID string
	attempt  int
	target   string
}

func (s *SelfServiceProvisioningService) executeProvisionCluster(ctx context.Context, spec contracts.ClusterSpec) (*contracts.ClusterRecord, error) {
	logger := observability.GetLogger()
	if err := s.verifyApprovalIfPresent(ctx); err != nil {
		logger.Warn(ctx, "provision cluster rejected by approval/plan pinning gate", observability.String("cluster_id", spec.ClusterID), observability.String("error", err.Error()))
		return nil, err
	}
	resSpec := contracts.ReservationSpec{FallbackTenant: spec.ProjectID, ResourceKind: "CLUSTER", RawName: spec.ClusterID, QuotaUnits: 1, IPBlocks: 1}
	ref, err := s.prepareProvisioning(ctx, resSpec)
	if err != nil {
		return nil, err
	}
	rec, err := s.clusterPort.ProvisionCluster(ctx, spec)
	if err != nil {
		return nil, s.handleProvisionFailure(ctx, ref, err)
	}
	return rec, s.finalizeProvisionSuccess(ctx, ref)
}

func (s *SelfServiceProvisioningService) prepareProvisioning(ctx context.Context, spec contracts.ReservationSpec) (provisionRef, error) {
	logger := observability.GetLogger()
	reservationID, err := s.reserveBeforeEffect(ctx, spec)
	if err != nil {
		logger.Warn(ctx, "provision rejected by capacity/name reservation", observability.String("target", spec.RawName), observability.String("error", err.Error()))
		return provisionRef{}, err
	}
	intentID, attempt, err := s.recordIntentBeforeEffect(ctx, spec.FallbackTenant, spec.ResourceKind, spec.RawName)
	if err != nil {
		s.releaseReservation(ctx, reservationID)
		logger.Error(ctx, "provision aborted: intent persistence failed", observability.String("target", spec.RawName), observability.String("error", err.Error()))
		return provisionRef{}, err
	}
	return provisionRef{resID: reservationID, intentID: intentID, attempt: attempt, target: spec.RawName}, nil
}

func (s *SelfServiceProvisioningService) handleProvisionFailure(ctx context.Context, ref provisionRef, cause error) error {
	s.releaseReservation(ctx, ref.resID)
	spec := contracts.OutcomeRecordSpec{IntentID: ref.intentID, Attempt: ref.attempt, Status: "FAILED", ErrMsg: cause.Error()}
	if outcomeErr := s.recordOutcomeAfterEffect(ctx, spec); outcomeErr != nil {
		observability.GetLogger().Warn(ctx, "provision outcome fenced", observability.String("target", ref.target), observability.String("error", outcomeErr.Error()))
		return outcomeErr
	}
	observability.GetLogger().Warn(ctx, "provision failed", observability.String("target", ref.target), observability.String("error", cause.Error()))
	return cause
}

func (s *SelfServiceProvisioningService) finalizeProvisionSuccess(ctx context.Context, ref provisionRef) error {
	s.commitReservation(ctx, ref.resID)
	spec := contracts.OutcomeRecordSpec{IntentID: ref.intentID, Attempt: ref.attempt, Status: "READY", OutcomeID: ref.target}
	if err := s.recordOutcomeAfterEffect(ctx, spec); err != nil {
		observability.GetLogger().Warn(ctx, "provision outcome fenced", observability.String("target", ref.target), observability.String("error", err.Error()))
		return err
	}
	observability.GetLogger().Info(ctx, "provisioned resource", observability.String("target", ref.target))
	return nil
}

func (s *SelfServiceProvisioningService) GetCluster(ctx context.Context, clusterID string) (*contracts.ClusterRecord, error) {
	return observability.RunTraced(ctx, "self_service.service.get_cluster", func(ctx context.Context) (*contracts.ClusterRecord, error) {
		if s.clusterPort == nil {
			err := instrument.NewError("internal", "cluster provisioner port is not configured")
			observability.GetLogger().Error(ctx, "get cluster failed: port not configured", observability.String("error", err.Error()))
			return nil, err
		}
		rec, err := s.clusterPort.GetCluster(ctx, clusterID)
		if err != nil {
			observability.GetLogger().Warn(ctx, "get cluster not found",
				observability.String("cluster_id", clusterID),
				observability.String("error", err.Error()),
			)
			return nil, err
		}
		return rec, nil
	}, attribute.String("cluster.id", clusterID))
}

func (s *SelfServiceProvisioningService) ListClusters(ctx context.Context, tenantID string) ([]contracts.ClusterRecord, error) {
	return observability.RunTraced(ctx, "self_service.service.list_clusters", func(ctx context.Context) ([]contracts.ClusterRecord, error) {
		clusters := make([]contracts.ClusterRecord, 0)
		if s.ledgerPort == nil || s.clusterPort == nil {
			return clusters, nil
		}
		intents, err := s.ledgerPort.ListIntents(ctx, tenantID, 100)
		if err != nil {
			return nil, err
		}
		seen := make(map[string]bool)
		for _, intent := range intents {
			if intent.ResourceKind != "CLUSTER" || intent.OutcomeID == "" || seen[intent.OutcomeID] {
				continue
			}
			rec, getErr := s.clusterPort.GetCluster(ctx, intent.OutcomeID)
			if getErr != nil {
				recordRecovered(ctx, "cluster_skipped", getErr)
				continue
			}
			if rec != nil {
				seen[intent.OutcomeID] = true
				clusters = append(clusters, *rec)
			}
		}
		return clusters, nil
	}, attribute.String("tenant.id", tenantID))
}

func (s *SelfServiceProvisioningService) ValidateClusterPosture(ctx context.Context, clusterID string) (*contracts.ClusterPostureReport, error) {
	return observability.RunTraced(ctx, "self_service.service.validate_posture", func(ctx context.Context) (*contracts.ClusterPostureReport, error) {
		if s.clusterPort == nil {
			err := instrument.NewError("internal", "cluster provisioner port is not configured")
			observability.GetLogger().Error(ctx, "validate posture failed: port not configured", observability.String("error", err.Error()))
			return nil, err
		}
		report, err := s.clusterPort.ValidatePosture(ctx, clusterID)
		if err != nil {
			observability.GetLogger().Warn(ctx, "validate posture failed",
				observability.String("cluster_id", clusterID),
				observability.String("error", err.Error()),
			)
			return nil, err
		}
		return report, nil
	}, attribute.String("cluster.id", clusterID))
}

func (s *SelfServiceProvisioningService) ProvisionWorkloadIdentity(ctx context.Context, spec contracts.WorkloadIdentitySpec) (*contracts.ResourceManifestResult, error) {
	return observability.RunTraced(ctx, "self_service.service.provision_workload_identity", func(ctx context.Context) (*contracts.ResourceManifestResult, error) {
		if s.cloudResourcePort == nil {
			err := instrument.NewError("internal", "cloud resource provisioner port is not configured")
			observability.GetLogger().Error(ctx, "provision workload identity failed: port not configured", observability.String("error", err.Error()))
			return nil, err
		}
		return s.executeProvisionWorkloadIdentity(ctx, spec)
	}, attribute.String("project.id", spec.ProjectID), attribute.String("ksa.name", spec.KSAName))
}

func (s *SelfServiceProvisioningService) executeProvisionWorkloadIdentity(ctx context.Context, spec contracts.WorkloadIdentitySpec) (*contracts.ResourceManifestResult, error) {
	targetID := spec.ProjectID + "/" + spec.Namespace + "/" + spec.KSAName
	if err := s.verifyApprovalIfPresent(ctx); err != nil {
		observability.GetLogger().Warn(ctx, "provision workload identity rejected by approval/plan pinning gate", observability.String("target_id", targetID), observability.String("error", err.Error()))
		return nil, err
	}
	resSpec := contracts.ReservationSpec{FallbackTenant: spec.Metadata.Owner, ResourceKind: "WORKLOAD_IDENTITY", RawName: targetID, QuotaUnits: 1}
	ref, err := s.prepareProvisioning(ctx, resSpec)
	if err != nil {
		return nil, err
	}
	res, err := s.cloudResourcePort.ProvisionWorkloadIdentity(ctx, spec)
	if err != nil {
		return nil, s.handleProvisionFailure(ctx, ref, err)
	}
	return res, s.finalizeProvisionSuccess(ctx, ref)
}

func (s *SelfServiceProvisioningService) ReconcileLedger(ctx context.Context, activeWorkloadIDs []string) (*contracts.LedgerReconciliationReport, error) {
	return observability.RunTraced(ctx, "self_service.service.reconcile_ledger", func(ctx context.Context) (*contracts.LedgerReconciliationReport, error) {
		if s.cloudResourcePort == nil {
			err := instrument.NewError("internal", "cloud resource provisioner port is not configured")
			observability.GetLogger().Error(ctx, "reconcile ledger failed: port not configured", observability.String("error", err.Error()))
			return nil, err
		}
		report, err := s.cloudResourcePort.ReconcileLedger(ctx, activeWorkloadIDs)
		if err != nil {
			observability.GetLogger().Error(ctx, "reconcile ledger failed", observability.String("error", err.Error()))
			return nil, err
		}
		return report, nil
	}, attribute.Int("active_workloads.count", len(activeWorkloadIDs)))
}

type attemptContextKey struct{}

func WithProvisionAttempt(ctx context.Context, attempt int) context.Context {
	return context.WithValue(ctx, attemptContextKey{}, attempt)
}

func extractProvisionAttempt(ctx context.Context) int {
	if val, ok := ctx.Value(attemptContextKey{}).(int); ok && val > 0 {
		return val
	}
	return 1
}

func (s *SelfServiceProvisioningService) recordIntentBeforeEffect(ctx context.Context, fallbackTenant string, resourceKind string, targetID string) (string, int, error) {
	attempt := extractProvisionAttempt(ctx)
	if s.ledgerPort == nil || targetID == "" {
		return "", attempt, nil
	}
	tenantID := observability.ExtractTenantID(ctx)
	if tenantID == "" {
		tenantID = fallbackTenant
	}
	if tenantID == "" {
		return "", attempt, errors.NewValidationError("tenant scope is required")
	}
	intentID := fmt.Sprintf("ssp-%s-%s", resourceKind, ids.Hex(13))
	sum := sha256.Sum256([]byte(intentID + ":" + tenantID + ":" + targetID))
	publicID := "sspi_" + hex.EncodeToString(sum[:13])
	err := s.ledgerPort.RecordIntent(ctx, contracts.ProvisioningIntent{
		ID:           intentID,
		PublicID:     publicID,
		TenantID:     tenantID,
		ResourceKind: resourceKind,
		TargetID:     targetID,
		Attempt:      attempt,
		Status:       "PENDING",
	})
	if err != nil {
		return "", attempt, err
	}
	return intentID, attempt, nil
}

func (s *SelfServiceProvisioningService) recordOutcomeAfterEffect(ctx context.Context, spec contracts.OutcomeRecordSpec) error {
	if s.ledgerPort == nil || spec.IntentID == "" {
		return nil
	}
	return s.ledgerPort.RecordOutcome(ctx, spec)
}

func (s *SelfServiceProvisioningService) reserveBeforeEffect(ctx context.Context, spec contracts.ReservationSpec) (string, error) {
	if s.reservationPort == nil || rules.NormalizeResourceName(spec.RawName) == "" {
		return "", nil
	}
	tenantID := observability.ExtractTenantID(ctx)
	if tenantID == "" {
		tenantID = spec.FallbackTenant
	}
	if tenantID == "" {
		return "", errors.NewValidationError("tenant scope is required")
	}
	rec, err := s.reservationPort.Reserve(ctx, contracts.ReservationRequest{
		TenantID: tenantID, ResourceKind: spec.ResourceKind, RawName: spec.RawName,
		NormalizedName: rules.NormalizeResourceName(spec.RawName), QuotaUnits: spec.QuotaUnits, IPCIDRBlocks: spec.IPBlocks,
	})
	if err != nil {
		return "", err
	}
	return rec.ID, nil
}

func (s *SelfServiceProvisioningService) commitReservation(ctx context.Context, reservationID string) {
	if s.reservationPort == nil || reservationID == "" {
		return
	}
	if err := s.reservationPort.Commit(ctx, reservationID); err != nil {
		recordRecovered(ctx, "reservation_commit_failed", err)
	}
}

func (s *SelfServiceProvisioningService) releaseReservation(ctx context.Context, reservationID string) {
	if s.reservationPort == nil || reservationID == "" {
		return
	}
	if err := s.reservationPort.Release(ctx, reservationID); err != nil {
		recordRecovered(ctx, "reservation_release_failed", err)
	}
}

type approvalPinContextKey struct{}

type approvalPinContext struct {
	approvalID      string
	plan            contracts.PinnedPlan
	maxPeriodBudget int
}

func WithApprovalPin(ctx context.Context, approvalID string, plan contracts.PinnedPlan, maxPeriodBudget int) context.Context {
	return context.WithValue(ctx, approvalPinContextKey{}, approvalPinContext{
		approvalID:      approvalID,
		plan:            plan,
		maxPeriodBudget: maxPeriodBudget,
	})
}

func (s *SelfServiceProvisioningService) verifyApprovalIfPresent(ctx context.Context) error {
	if s.approvalPort == nil {
		return nil
	}
	pin, ok := ctx.Value(approvalPinContextKey{}).(approvalPinContext)
	if !ok || pin.approvalID == "" {
		return nil
	}
	return s.approvalPort.VerifyAndConsumeApproval(ctx, pin.approvalID, pin.plan, pin.maxPeriodBudget)
}

func (s *SelfServiceProvisioningService) RunSweeper(ctx context.Context) (*contracts.SweeperReport, error) {
	return instrument.SpanResult(ctx, "self_service.service.run_sweeper", func(ctx context.Context) (*contracts.SweeperReport, error) {
		if s.governancePort == nil {
			return &contracts.SweeperReport{
				UntrackedIntents: make([]string, 0),
				DuplicateTargets: make([]string, 0),
			}, nil
		}
		return s.governancePort.RunSweeper(ctx)
	})
}

type clusterUnregisterer interface {
	UnregisterCluster(ctx context.Context, clusterID string) error
}

func (s *SelfServiceProvisioningService) UnregisterCluster(ctx context.Context, clusterID string) error {
	_, err := observability.RunTraced(ctx, "self_service.service.unregister_cluster", func(ctx context.Context) (struct{}, error) {
		reg, ok := s.clusterPort.(clusterUnregisterer)
		if !ok {
			return struct{}{}, errors.NewDownstreamUnavailableError("cluster registry is not configured")
		}
		return struct{}{}, reg.UnregisterCluster(ctx, clusterID)
	}, attribute.String("cluster.id", clusterID))
	return err
}
