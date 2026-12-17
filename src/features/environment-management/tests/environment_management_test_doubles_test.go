/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TEST-ONLY DOUBLES (V.3 role 14)

 1. Role:
    - Isolates GCP/control-plane doubles (external systems only) strictly within *_test.go;
    storage always uses the real PostgreSQL adapters.
 2. Invariants:
    - Compiled only under `go test`; zero inline comments below this header; <= 30 lines per function.
*/
package tests

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	infradb "internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	suffixMu    sync.Mutex
	suffixByRun = map[string]string{}
	suffixSalt  = saltFromClock()
)

func saltFromClock() string {
	raw := strconv.FormatInt(time.Now().UnixMicro(), 36)
	return raw[len(raw)-8:]
}

func testSuffix(t *testing.T) string {
	t.Helper()
	suffixMu.Lock()
	defer suffixMu.Unlock()
	s, ok := suffixByRun[t.Name()]
	if !ok {
		s = "-" + suffixSalt + strconv.Itoa(len(suffixByRun))
		suffixByRun[t.Name()] = s
	}
	return s
}

func platformCtx() context.Context {
	return infradb.WithPlatformScope(context.Background())
}

func tenantCtx(tenant string) context.Context {
	return infradb.WithTenantScope(context.Background(), tenant)
}

func newPostgresRegistry(t *testing.T) *adapters.PostgresRegistryAdapter {
	t.Helper()
	return adapters.NewPostgresRegistryAdapter(openRequiredTestDB(t))
}

func newPostgresProjectRepo(t *testing.T) *adapters.PostgresRepositoryAdapter {
	t.Helper()
	return adapters.NewPostgresRepositoryAdapter(openRequiredTestDB(t))
}

type projectProvisionerDouble struct {
	mu            sync.RWMutex
	Existing      map[string]bool
	EnabledAPIs   map[string][]string
	LinkedBilling map[string]string
}

func newProjectProvisionerDouble() *projectProvisionerDouble {
	return &projectProvisionerDouble{
		Existing:      make(map[string]bool),
		EnabledAPIs:   make(map[string][]string),
		LinkedBilling: make(map[string]string),
	}
}

func (a *projectProvisionerDouble) CreateProject(_ context.Context, projectID, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Existing[projectID] = true
	return nil
}

func (a *projectProvisionerDouble) VerifyExistingProject(_ context.Context, projectID string) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.Existing[projectID] {
		return sharedErrors.NewNotFoundError("existing GCP project not found or orchestrator lacks IAM permissions")
	}
	return nil
}

func (a *projectProvisionerDouble) LinkBillingAccount(_ context.Context, projectID, billingAccountID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.LinkedBilling[projectID] = billingAccountID
	return nil
}

func (a *projectProvisionerDouble) BatchEnableAPIs(_ context.Context, projectID string, apis []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.EnabledAPIs[projectID] = append([]string(nil), apis...)
	return nil
}

type controlPlaneDouble struct {
	mu                   sync.RWMutex
	CommittedPRs         map[string]string
	PAMGrants            map[string]int64
	DryRunStagedFlows    map[string]bool
	DryRunViolations     map[string]bool
	CleanedPreviewEdge   map[string]bool
	ProvisionedClusters  map[string]string
	ExecutedPlanHashes   []string
	AdoptPlanJSON        string
	PlanHashOverride     string
	ExpectedPlanHashFail bool
	AppliedFlows         map[string][]string
	RevokedFlows         map[string]bool
	ExecutedSteps        []string
	PublishedEvents      []contracts.OutboxEvent
	DriftResults         map[string]contracts.TerraformDriftResult
	PostureOverride      *contracts.PostureCheckInput
	AuditOverride        *contracts.AdoptionAuditInput
	Disabled             bool
}

func newControlPlaneDouble() *controlPlaneDouble {
	return &controlPlaneDouble{
		CommittedPRs: make(map[string]string), PAMGrants: make(map[string]int64),
		AppliedFlows: make(map[string][]string), RevokedFlows: make(map[string]bool),
		DryRunStagedFlows: make(map[string]bool), DryRunViolations: make(map[string]bool),
		CleanedPreviewEdge: make(map[string]bool), ProvisionedClusters: make(map[string]string),
		DriftResults: make(map[string]contracts.TerraformDriftResult),
	}
}

func (m *controlPlaneDouble) ExchangeSTSToken(_ context.Context, audience, subjectToken string) (string, error) {
	if m.Disabled || audience == "" || subjectToken == "" {
		return "", sharedErrors.NewDownstreamUnavailableError("sts exchange unavailable or invalid")
	}
	return "sts-federated-token", nil
}

func (m *controlPlaneDouble) ImpersonateServiceAccount(_ context.Context, authToken, saEmail string, lifetimeSeconds int64) (string, error) {
	if m.Disabled || authToken == "" || saEmail == "" || lifetimeSeconds <= 0 {
		return "", sharedErrors.NewDownstreamUnavailableError("impersonation unavailable or invalid")
	}
	return "short-lived-access-token", nil
}

func (m *controlPlaneDouble) VerifyPosture(_ context.Context, _, _, _ string) (contracts.PostureCheckInput, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.PostureCheckInput{}, sharedErrors.NewDownstreamUnavailableError("control-plane verifier disabled")
	}
	if m.PostureOverride != nil {
		return *m.PostureOverride, nil
	}
	return contracts.PostureCheckInput{
		ProjectExists: true, BillingLinked: true, EnabledAPIs: contracts.DefaultRequiredGCPAPIs,
		OrgPoliciesValid: true, DenyPoliciesValid: true, SharedVPCAttached: true,
		HasExternalIPs: false, PerimeterEnforced: true, AuditSinksActive: true,
	}, nil
}

func (m *controlPlaneDouble) AuditProject(_ context.Context, _, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.AdoptionAuditInput{}, sharedErrors.NewDownstreamUnavailableError("control-plane audit disabled")
	}
	if m.AuditOverride != nil {
		return *m.AuditOverride, nil
	}
	return contracts.AdoptionAuditInput{ParentFolderID: expectedFolder, BillingAccountID: expectedBilling, ExpectedBillingID: expectedBilling}, nil
}

func (m *controlPlaneDouble) CommitTerraformAndOpenPR(_ context.Context, stackName, branchName, renderedJSON string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", sharedErrors.NewDownstreamUnavailableError("git-host disabled")
	}
	m.CommittedPRs[stackName] = renderedJSON
	return fmt.Sprintf("https://git.internal/pulls/%s/%s", stackName, branchName), nil
}

func (m *controlPlaneDouble) TriggerTerraformDrift(_ context.Context, stackName string) (contracts.TerraformDriftResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.TerraformDriftResult{}, sharedErrors.NewDownstreamUnavailableError("ci-runner disabled")
	}
	if d, ok := m.DriftResults[stackName]; ok {
		return d, nil
	}
	return contracts.TerraformDriftResult{Stack: stackName, ExitCode: 0, DriftDetected: false, ActionRequired: "NONE"}, nil
}

func (m *controlPlaneDouble) RequestPAMGrant(_ context.Context, envUID string, req contracts.CreateAccessRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("pam disabled")
	}
	m.PAMGrants[envUID+":"+req.Requester] = req.DurationSeconds
	return nil
}

func (m *controlPlaneDouble) ApplyFlowControls(_ context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	m.AppliedFlows[flow.ID] = []string{perimeterID, string(flow.Kind)}
	delete(m.RevokedFlows, flow.ID)
	return nil
}

func (m *controlPlaneDouble) StageDryRunFlowControls(_ context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	m.DryRunStagedFlows[flow.ID+":"+perimeterID] = true
	return nil
}

func (m *controlPlaneDouble) CheckDryRunViolations(_ context.Context, flow contracts.CrossEnvFlow, _ string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DryRunViolations[flow.ID], nil
}

func (m *controlPlaneDouble) RevokeFlowControls(_ context.Context, flow contracts.CrossEnvFlow, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	delete(m.AppliedFlows, flow.ID)
	m.RevokedFlows[flow.ID] = true
	return nil
}

func (m *controlPlaneDouble) ExecuteStep(_ context.Context, targetID, stepID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("step executor disabled")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, targetID+":"+stepID)
	return nil
}

func (m *controlPlaneDouble) ExecuteStepWithPlan(_ context.Context, targetID, stepID, planHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("step executor disabled")
	}
	if m.ExpectedPlanHashFail {
		return sharedErrors.NewConflictError("saved plan_hash mismatch against ledger plan")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, targetID+":"+stepID)
	m.ExecutedPlanHashes = append(m.ExecutedPlanHashes, planHash)
	return nil
}

func (m *controlPlaneDouble) ExecuteTerraformPlanStep(_ context.Context, targetID, mode string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", sharedErrors.NewDownstreamUnavailableError("plan executor disabled")
	}
	if mode == string(contracts.EnvironmentModeAdopt) && m.AdoptPlanJSON != "" {
		if err := rules.ValidateAdoptPlanJSON(m.AdoptPlanJSON); err != nil {
			return "", sharedErrors.NewConflictError(err.Error())
		}
	}
	m.ExecutedSteps = append(m.ExecutedSteps, targetID+":terraform_plan")
	if m.PlanHashOverride != "" {
		return m.PlanHashOverride, nil
	}
	return "sha256:tfplan-" + targetID, nil
}

func (m *controlPlaneDouble) EnsureRegionalKMSAndCluster(_ context.Context, projectID, region, envUID, subnetCIDR string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", sharedErrors.NewDownstreamUnavailableError("kms/gke disabled")
	}
	key := "projects/" + projectID + "/locations/" + region + "/keyRings/" + envUID + "/cryptoKeys/env-cmek"
	m.ProvisionedClusters[envUID+":"+region] = subnetCIDR
	return key, nil
}

func (m *controlPlaneDouble) CleanupPreviewEdgeResources(_ context.Context, preview contracts.EphemeralPreview) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("dns/iap cleanup disabled")
	}
	m.CleanedPreviewEdge[preview.ID] = true
	return nil
}

func (m *controlPlaneDouble) RetireEnvironmentResources(_ context.Context, env contracts.Environment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("retire gcp disabled")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, env.EnvUID+":gcp_projects_delete")
	return nil
}

func (m *controlPlaneDouble) BootstrapGCPControlPlane(_ context.Context, req contracts.BootstrapGCPRequest) (contracts.BootstrapGCPResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return contracts.BootstrapGCPResult{}, sharedErrors.NewDownstreamUnavailableError("gcp bootstrap disabled")
	}
	topo := req.Topology
	if topo == "" {
		topo = "dual"
	}
	reader := "sa-env-reader@" + req.ProjectID + ".iam.gserviceaccount.com"
	prov := "sa-env-provisioner@" + req.ProjectID + ".iam.gserviceaccount.com"
	return contracts.BootstrapGCPResult{
		ProjectID: req.ProjectID, TargetFolderOrOrg: req.TargetFolderOrOrg,
		RuntimeSA: req.RuntimeSA, Topology: topo, DryRun: req.DryRun,
		Accounts: []contracts.BootstrapGCPSAResult{
			{AccountID: "sa-env-reader", Email: reader, Status: "CREATED", TokenCreatorOK: true},
			{AccountID: "sa-env-provisioner", Email: prov, Status: "CREATED", TokenCreatorOK: true},
		},
		ServiceAccountsMap: map[string]string{
			"verifier": reader, "logging": reader, "project_factory": prov, "iam_binder": prov,
		},
	}, nil
}

func (m *controlPlaneDouble) PublishAlertEvent(_ context.Context, ev contracts.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("outbox publisher disabled")
	}
	m.PublishedEvents = append(m.PublishedEvents, ev)
	return nil
}

type failingPreviewCleanup struct {
	*controlPlaneDouble
	failID string
}

func (f *failingPreviewCleanup) CleanupPreviewEdgeResources(ctx context.Context, preview contracts.EphemeralPreview) error {
	if preview.ID == f.failID {
		return sharedErrors.NewDownstreamUnavailableError("dns/iap cleanup disabled")
	}
	return f.controlPlaneDouble.CleanupPreviewEdgeResources(ctx, preview)
}
