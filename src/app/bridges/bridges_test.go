// Package bridges verifies Layer-3 cross-feature bridges via root index interfaces only (X-03, GO-INT-001).
package bridges_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"internal-developer-platform/src/app/bridges"
	costallocation "internal-developer-platform/src/features/cost-allocation"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
)

type stubRBACBridgeProvider struct{}

func (s *stubRBACBridgeProvider) EvaluateTaskLease(_ context.Context, req rbac.TaskLeaseEvalRequest) (rbac.TaskLeaseEvalResult, error) {
	if req.TokenExpired || req.LeaseExpired || !req.HasSignedTaskLease {
		return rbac.TaskLeaseEvalResult{Granted: false, Reason: "expired or unsigned lease", Directive: "DENY"}, fmt.Errorf("unauthorized")
	}
	return rbac.TaskLeaseEvalResult{Granted: true, Directive: "PROCEED"}, nil
}

func (s *stubRBACBridgeProvider) EvaluateAsyncJobDrift(_ context.Context, _ string, _ string, queueLatency time.Duration) (rbac.AsyncJobDriftEvalResult, error) {
	if queueLatency > 15*time.Minute {
		return rbac.AsyncJobDriftEvalResult{Granted: false, Reason: "stale async job", Directive: "DISCARD"}, fmt.Errorf("revoked")
	}
	return rbac.AsyncJobDriftEvalResult{Granted: true, Directive: "PROCEED"}, nil
}

type stubRegimeBridgeProvider struct{}

func (s *stubRegimeBridgeProvider) EvaluateWorkloadCompliance(_ context.Context, _ string, input platformregime.WorkloadComplianceEvalInput) (bool, []platformregime.WorkloadComplianceEvalViolation, error) {
	if input.AuditRetentionDays < 90 || (input.HasEncryptedSecrets && input.KMSKeyURI == "") {
		return false, []platformregime.WorkloadComplianceEvalViolation{{Rule: "REGIME-RETENTION-KMS", Message: "insufficient retention or missing KMS key"}}, nil
	}
	return true, nil, nil
}

type stubPolicyBridgeProvider struct{}

func (s *stubPolicyBridgeProvider) GetActiveExceptionForWorkload(_ context.Context, tenantID string, namespace string, workloadName string) (*policyascode.ActiveWorkloadException, error) {
	if tenantID == "tenant-1" && namespace == "ns-1" && workloadName == "api-worker" {
		return &policyascode.ActiveWorkloadException{PublicID: "EXC-BRIDGE-01", ApproverID: "sec-lead"}, nil
	}
	return nil, nil
}

func TestGitopsRBACBridge_EvaluatesTaskLease(t *testing.T) {
	var port gitopsreconciliation.TaskLeaseBridge = bridges.NewGitopsRBACBridge(&stubRBACBridgeProvider{})

	res, err := port.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{
		SubjectID:    "runner-1",
		TenantID:     "tenant-1",
		LeaseToken:   "signed-lease-tok",
		TokenExpired: false,
		LeaseExpired: false,
	})
	if err != nil || !res.Granted {
		t.Fatalf("expected valid lease to grant, got res=%+v err=%v", res, err)
	}

	res, err = port.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{
		SubjectID:    "runner-1",
		TenantID:     "tenant-1",
		LeaseToken:   "signed-lease-tok",
		TokenExpired: true,
		LeaseExpired: true,
	})
	if err == nil || res.Granted {
		t.Fatalf("expected expired lease + expired token to deny, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadRBACBridge_EvaluatesAsyncJobDrift(t *testing.T) {
	var port kubernetesworkloadprovisioning.AsyncDriftBridge = bridges.NewWorkloadRBACBridge(&stubRBACBridgeProvider{})

	res, err := port.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{
		SubjectID:    "worker-1",
		JTI:          "jti-ok",
		QueueLatency: 5 * time.Second,
	})
	if err != nil || res.Revoked || !res.Granted {
		t.Fatalf("expected short-latency async job to pass, got res=%+v err=%v", res, err)
	}

	res, err = port.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{
		SubjectID:    "worker-1",
		JTI:          "jti-stale",
		QueueLatency: 2 * time.Hour,
	})
	if err == nil || !res.Revoked || res.Granted {
		t.Fatalf("expected stale async job to be revoked, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadRegimeBridge_EvaluatesCompliance(t *testing.T) {
	var guard kubernetesworkloadprovisioning.RegimeGuardBridge = bridges.NewWorkloadRegimeBridge(&stubRegimeBridgeProvider{})

	res, err := guard.EvaluateWorkloadRegime(context.Background(), kubernetesworkloadprovisioning.RegimeEvaluationRequest{
		TenantID:            "tenant-1",
		Namespace:           "fintech-prod",
		AuditRetentionDays:  30,
		HasEncryptedSecrets: true,
		KMSKeyURI:           "",
	})
	if err != nil || res.Allowed || len(res.Violations) == 0 {
		t.Fatalf("expected regime violation for low retention and missing KMS key, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadPolicyBridge_FetchesActiveException(t *testing.T) {
	var guard kubernetesworkloadprovisioning.PolicyExceptionBridge = bridges.NewWorkloadPolicyBridge(&stubPolicyBridgeProvider{})

	exc, err := guard.GetActiveExceptionForWorkload(context.Background(), "tenant-1", "ns-1", "api-worker")
	if err != nil || exc == nil || exc.PublicID != "EXC-BRIDGE-01" {
		t.Fatalf("expected active exception EXC-BRIDGE-01 via bridge, got exc=%+v err=%v", exc, err)
	}
}

type stubDRBridgeProvider struct {
	fencedWorkloads map[string]bool
	forceErr        error
}

func (s *stubDRBridgeProvider) IsWorkloadFenced(_ context.Context, _ string, workloadID string) (bool, error) {
	if s.forceErr != nil {
		return false, s.forceErr
	}
	return s.fencedWorkloads[workloadID], nil
}

func (s *stubDRBridgeProvider) GetFencingEpoch(_ context.Context, _ string) (int64, error) {
	return 1, nil
}

func TestDeploymentDRBridge_EvaluatesFencing(t *testing.T) {
	provider := &stubDRBridgeProvider{
		fencedWorkloads: map[string]bool{
			"payments-service": true,
			"catalog-service":  false,
		},
	}
	bridge := bridges.NewDeploymentDRBridge(provider)

	fenced, err := bridge.IsWorkloadFenced(context.Background(), "tenant-1", "payments-service")
	if err != nil || !fenced {
		t.Fatalf("expected payments-service to be fenced, got fenced=%v err=%v", fenced, err)
	}

	notFenced, err := bridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err != nil || notFenced {
		t.Fatalf("expected catalog-service to NOT be fenced, got notFenced=%v err=%v", notFenced, err)
	}
}

func TestDeploymentDRBridge_FailsClosedOnNilProviderErrorsKillSwitchAndDeadline(t *testing.T) {
	nilBridge := bridges.NewDeploymentDRBridge(nil)
	fenced, err := nilBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected nil provider to fail closed (fenced=true, err!=nil), got fenced=%v err=%v", fenced, err)
	}

	errBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{forceErr: fmt.Errorf("db unavailable")})
	fenced, err = errBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected provider error to fail closed (fenced=true, err!=nil), got fenced=%v err=%v", fenced, err)
	}

	killBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{fencedWorkloads: map[string]bool{"catalog-service": false}})
	killBridge.SetDisabled(true)
	fenced, err = killBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected kill switch to fail closed, got fenced=%v err=%v", fenced, err)
	}

	tightCtx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	activeBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{fencedWorkloads: map[string]bool{"catalog-service": false}})
	fenced, err = activeBridge.IsWorkloadFenced(tightCtx, "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected insufficient deadline budget to fail closed, got fenced=%v err=%v", fenced, err)
	}
}

type stubCatalogBridgeProvider struct {
	owner string
	err   error
}

func (s *stubCatalogBridgeProvider) GetServiceOwner(_ context.Context, _ string, serviceID string) (servicecatalog.CatalogServiceSummary, error) {
	if s.err != nil {
		return servicecatalog.CatalogServiceSummary{}, s.err
	}
	return servicecatalog.CatalogServiceSummary{ID: serviceID, Name: "billing-api", Owner: s.owner, Status: "ACTIVE"}, nil
}

func TestCostCatalogBridge_AndHardenedBridgesFailClosed(t *testing.T) {
	var ccPort costallocation.CatalogLabelBridge = bridges.NewCostCatalogBridge(&stubCatalogBridgeProvider{owner: "team-finops"})
	label, err := ccPort.ValidateServiceOwner(context.Background(), "tenant-1", "svc-1")
	if err != nil || label.Owner != "team-finops" {
		t.Fatalf("expected team-finops owner, got label=%+v err=%v", label, err)
	}

	ccNil := bridges.NewCostCatalogBridge(nil)
	if _, err := ccNil.ValidateServiceOwner(context.Background(), "tenant-1", "svc-1"); err == nil {
		t.Fatal("expected nil catalog bridge to fail closed")
	}

	grNil := bridges.NewGitopsRBACBridge(nil)
	if res, err := grNil.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{}); err == nil || res.Granted {
		t.Fatalf("expected nil gitops-rbac bridge to fail closed, got res=%+v err=%v", res, err)
	}

	wrNil := bridges.NewWorkloadRegimeBridge(nil)
	if res, err := wrNil.EvaluateWorkloadRegime(context.Background(), kubernetesworkloadprovisioning.RegimeEvaluationRequest{}); err == nil || res.Allowed {
		t.Fatalf("expected nil workload-regime bridge to fail closed, got res=%+v err=%v", res, err)
	}

	wpKill := bridges.NewWorkloadPolicyBridge(&stubPolicyBridgeProvider{})
	wpKill.SetDisabled(true)
	if _, err := wpKill.GetActiveExceptionForWorkload(context.Background(), "tenant-1", "ns-1", "api-worker"); err == nil {
		t.Fatal("expected kill-switched workload-policy bridge to fail closed")
	}

	wrbacKill := bridges.NewWorkloadRBACBridge(&stubRBACBridgeProvider{})
	wrbacKill.SetDisabled(true)
	if res, err := wrbacKill.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{}); err == nil || !res.Revoked {
		t.Fatalf("expected kill-switched workload-rbac bridge to fail closed, got res=%+v err=%v", res, err)
	}
}
