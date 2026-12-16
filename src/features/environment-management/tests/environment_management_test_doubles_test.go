/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TEST-ONLY DOUBLES (V.3 role 14)

 1. Role:
    - Isolates in-memory repositories and GCP/control-plane stubs strictly within *_test.go
    so zero in-memory bypass code exists in production adapters or modules.
 2. Invariants:
    - Compiled only under `go test`; zero inline comments below this header; <= 30 lines per function.
*/
package tests

import (
	"context"
	"fmt"
	"sync"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type memoryRepositoryAdapter struct {
	mu       sync.RWMutex
	projects map[string]contracts.TenantProjectRecord
}

func newMemoryRepositoryAdapter() *memoryRepositoryAdapter {
	return &memoryRepositoryAdapter{projects: make(map[string]contracts.TenantProjectRecord)}
}

func (a *memoryRepositoryAdapter) SaveProject(_ context.Context, rec contracts.TenantProjectRecord, _ contracts.OnboardingStatus, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.projects[rec.TenantID+":"+rec.GCPProjectID] = rec
	return nil
}

func (a *memoryRepositoryAdapter) GetProject(_ context.Context, tenantID, gcpProjectID string) (*contracts.TenantProjectRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, ok := a.projects[tenantID+":"+gcpProjectID]
	if !ok {
		return nil, nil
	}
	return &rec, nil
}

func (a *memoryRepositoryAdapter) ListProjects(_ context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]contracts.TenantProjectRecord, 0)
	for _, rec := range a.projects {
		if rec.TenantID == tenantID {
			out = append(out, rec)
		}
	}
	return out, nil
}

type memoryProjectProvisionerAdapter struct {
	mu            sync.RWMutex
	Existing      map[string]bool
	EnabledAPIs   map[string][]string
	LinkedBilling map[string]string
}

func newMemoryProjectProvisionerAdapter() *memoryProjectProvisionerAdapter {
	return &memoryProjectProvisionerAdapter{
		Existing:      make(map[string]bool),
		EnabledAPIs:   make(map[string][]string),
		LinkedBilling: make(map[string]string),
	}
}

func (a *memoryProjectProvisionerAdapter) CreateProject(_ context.Context, projectID, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Existing[projectID] = true
	return nil
}

func (a *memoryProjectProvisionerAdapter) VerifyExistingProject(_ context.Context, projectID string) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.Existing[projectID] {
		return sharedErrors.NewNotFoundError("existing GCP project not found or orchestrator lacks IAM permissions")
	}
	return nil
}

func (a *memoryProjectProvisionerAdapter) LinkBillingAccount(_ context.Context, projectID, billingAccountID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.LinkedBilling[projectID] = billingAccountID
	return nil
}

func (a *memoryProjectProvisionerAdapter) BatchEnableAPIs(_ context.Context, projectID string, apis []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.EnabledAPIs[projectID] = append([]string(nil), apis...)
	return nil
}

type memoryControlPlaneAdapter struct {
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

func newMemoryControlPlaneAdapter() *memoryControlPlaneAdapter {
	return &memoryControlPlaneAdapter{
		CommittedPRs: make(map[string]string), PAMGrants: make(map[string]int64),
		AppliedFlows: make(map[string][]string), RevokedFlows: make(map[string]bool),
		DryRunStagedFlows: make(map[string]bool), DryRunViolations: make(map[string]bool),
		CleanedPreviewEdge: make(map[string]bool), ProvisionedClusters: make(map[string]string),
		DriftResults: make(map[string]contracts.TerraformDriftResult),
	}
}

func (m *memoryControlPlaneAdapter) ExchangeSTSToken(_ context.Context, audience, subjectToken string) (string, error) {
	if m.Disabled || audience == "" || subjectToken == "" {
		return "", sharedErrors.NewDownstreamUnavailableError("sts exchange unavailable or invalid")
	}
	return "sts-federated-token", nil
}

func (m *memoryControlPlaneAdapter) ImpersonateServiceAccount(_ context.Context, authToken, saEmail string, lifetimeSeconds int64) (string, error) {
	if m.Disabled || authToken == "" || saEmail == "" || lifetimeSeconds <= 0 {
		return "", sharedErrors.NewDownstreamUnavailableError("impersonation unavailable or invalid")
	}
	return "short-lived-access-token", nil
}

func (m *memoryControlPlaneAdapter) VerifyPosture(_ context.Context, _, _, _ string) (contracts.PostureCheckInput, error) {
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

func (m *memoryControlPlaneAdapter) AuditProject(_ context.Context, _, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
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

func (m *memoryControlPlaneAdapter) CommitTerraformAndOpenPR(_ context.Context, stackName, branchName, renderedJSON string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", sharedErrors.NewDownstreamUnavailableError("git-host disabled")
	}
	m.CommittedPRs[stackName] = renderedJSON
	return fmt.Sprintf("https://git.internal/pulls/%s/%s", stackName, branchName), nil
}

func (m *memoryControlPlaneAdapter) TriggerTerraformDrift(_ context.Context, stackName string) (contracts.TerraformDriftResult, error) {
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

func (m *memoryControlPlaneAdapter) RequestPAMGrant(_ context.Context, envUID string, req contracts.CreateAccessRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("pam disabled")
	}
	m.PAMGrants[envUID+":"+req.Requester] = req.DurationSeconds
	return nil
}

func (m *memoryControlPlaneAdapter) ApplyFlowControls(_ context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	m.AppliedFlows[flow.ID] = []string{perimeterID, string(flow.Kind)}
	delete(m.RevokedFlows, flow.ID)
	return nil
}

func (m *memoryControlPlaneAdapter) StageDryRunFlowControls(_ context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	m.DryRunStagedFlows[flow.ID+":"+perimeterID] = true
	return nil
}

func (m *memoryControlPlaneAdapter) CheckDryRunViolations(_ context.Context, flow contracts.CrossEnvFlow, _ string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DryRunViolations[flow.ID], nil
}

func (m *memoryControlPlaneAdapter) RevokeFlowControls(_ context.Context, flow contracts.CrossEnvFlow, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	delete(m.AppliedFlows, flow.ID)
	m.RevokedFlows[flow.ID] = true
	return nil
}

func (m *memoryControlPlaneAdapter) ExecuteStep(_ context.Context, targetID, stepID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("step executor disabled")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, targetID+":"+stepID)
	return nil
}

func (m *memoryControlPlaneAdapter) ExecuteStepWithPlan(_ context.Context, targetID, stepID, planHash string) error {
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

func (m *memoryControlPlaneAdapter) ExecuteTerraformPlanStep(_ context.Context, targetID, mode string) (string, error) {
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

func (m *memoryControlPlaneAdapter) EnsureRegionalKMSAndCluster(_ context.Context, projectID, region, envUID, subnetCIDR string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", sharedErrors.NewDownstreamUnavailableError("kms/gke disabled")
	}
	key := "projects/" + projectID + "/locations/" + region + "/keyRings/" + envUID + "/cryptoKeys/env-cmek"
	m.ProvisionedClusters[envUID+":"+region] = subnetCIDR
	return key, nil
}

func (m *memoryControlPlaneAdapter) CleanupPreviewEdgeResources(_ context.Context, preview contracts.EphemeralPreview) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("dns/iap cleanup disabled")
	}
	m.CleanedPreviewEdge[preview.ID] = true
	return nil
}

func (m *memoryControlPlaneAdapter) RetireEnvironmentResources(_ context.Context, env contracts.Environment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("retire gcp disabled")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, env.EnvUID+":gcp_projects_delete")
	return nil
}

func (m *memoryControlPlaneAdapter) BootstrapGCPControlPlane(_ context.Context, req contracts.BootstrapGCPRequest) (contracts.BootstrapGCPResult, error) {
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

func (m *memoryControlPlaneAdapter) PublishAlertEvent(_ context.Context, ev contracts.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return sharedErrors.NewDownstreamUnavailableError("outbox publisher disabled")
	}
	m.PublishedEvents = append(m.PublishedEvents, ev)
	return nil
}

type memoryRegistryAdapter struct {
	mu         sync.RWMutex
	classes    map[string]contracts.EnvironmentClass
	types      map[string]contracts.EnvironmentType
	envs       map[string]contracts.Environment
	previews   map[string]contracts.EphemeralPreview
	flows      map[string]contracts.CrossEnvFlow
	promotions map[string]contracts.Promotion
	accessReqs map[string]contracts.AccessRequest
	retiredIDs map[string]time.Time
	operations map[string]contracts.OperationLedgerEntry
	allocCIDRs map[string]map[string]bool
	outbox     []contracts.OutboxEvent
}

func newMemoryRegistryAdapter() *memoryRegistryAdapter {
	return &memoryRegistryAdapter{
		classes: make(map[string]contracts.EnvironmentClass), types: make(map[string]contracts.EnvironmentType),
		envs: make(map[string]contracts.Environment), previews: make(map[string]contracts.EphemeralPreview),
		flows: make(map[string]contracts.CrossEnvFlow), promotions: make(map[string]contracts.Promotion),
		accessReqs: make(map[string]contracts.AccessRequest), retiredIDs: make(map[string]time.Time),
		operations: make(map[string]contracts.OperationLedgerEntry), allocCIDRs: make(map[string]map[string]bool),
	}
}

func (m *memoryRegistryAdapter) UpsertEnvClass(_ context.Context, c contracts.EnvironmentClass) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.classes[c.ID] = c
	return nil
}

func (m *memoryRegistryAdapter) GetEnvClass(_ context.Context, idOrName string) (contracts.EnvironmentClass, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if c, ok := m.classes[idOrName]; ok {
		return c, nil
	}
	for _, c := range m.classes {
		if c.Name == idOrName {
			return c, nil
		}
	}
	return contracts.EnvironmentClass{}, adapters.ErrRegistryNotFound
}

func (m *memoryRegistryAdapter) ListEnvClasses(_ context.Context) ([]contracts.EnvironmentClass, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EnvironmentClass, 0, len(m.classes))
	for _, c := range m.classes {
		out = append(out, c)
	}
	return out, nil
}

func (m *memoryRegistryAdapter) UpsertEnvType(_ context.Context, t contracts.EnvironmentType) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.types[t.ID] = t
	return nil
}

func (m *memoryRegistryAdapter) GetEnvType(_ context.Context, idOrName string) (contracts.EnvironmentType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if t, ok := m.types[idOrName]; ok {
		return t, nil
	}
	for _, t := range m.types {
		if t.Name == idOrName {
			return t, nil
		}
	}
	return contracts.EnvironmentType{}, adapters.ErrRegistryNotFound
}

func (m *memoryRegistryAdapter) ListEnvTypes(_ context.Context) ([]contracts.EnvironmentType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EnvironmentType, 0, len(m.types))
	for _, t := range m.types {
		out = append(out, t)
	}
	return out, nil
}

func (m *memoryRegistryAdapter) SaveEnvironment(_ context.Context, env contracts.Environment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.envs[env.EnvUID] = env
	return nil
}

func (m *memoryRegistryAdapter) GetEnvironment(_ context.Context, envUID string) (contracts.Environment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	env, ok := m.envs[envUID]
	if !ok {
		return contracts.Environment{}, adapters.ErrRegistryNotFound
	}
	return env, nil
}

func (m *memoryRegistryAdapter) ListEnvironments(_ context.Context, tenantRef string) ([]contracts.Environment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.Environment, 0)
	for _, env := range m.envs {
		if tenantRef == "" || env.TenantRef == tenantRef {
			out = append(out, env)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) CountActiveEnvironmentsByTenantClass(_ context.Context, tenantRef, classRef string) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, env := range m.envs {
		if env.TenantRef == tenantRef && env.ClassRef == classRef && env.State != contracts.EnvironmentStateRetired {
			count++
		}
	}
	return count, nil
}

func (m *memoryRegistryAdapter) IsProjectIDRetired(_ context.Context, projectID string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.retiredIDs[projectID]
	return ok, nil
}

func (m *memoryRegistryAdapter) RetireProjectID(_ context.Context, projectID string, retiredAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retiredIDs[projectID] = retiredAt
	return nil
}

func (m *memoryRegistryAdapter) SavePreview(_ context.Context, p contracts.EphemeralPreview) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.previews {
		if existing.ID != p.ID && existing.TenantRef == p.TenantRef && existing.AppRef == p.AppRef && existing.PRRef == p.PRRef {
			return sharedErrors.NewConflictError("duplicate preview key")
		}
	}
	m.previews[p.ID] = p
	return nil
}

func (m *memoryRegistryAdapter) GetPreview(_ context.Context, id string) (contracts.EphemeralPreview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.previews[id]
	if !ok {
		return contracts.EphemeralPreview{}, adapters.ErrRegistryNotFound
	}
	return p, nil
}

func (m *memoryRegistryAdapter) GetPreviewByKey(_ context.Context, tenantRef, appRef, prRef string) (contracts.EphemeralPreview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.previews {
		if p.TenantRef == tenantRef && p.AppRef == appRef && p.PRRef == prRef {
			return p, nil
		}
	}
	return contracts.EphemeralPreview{}, adapters.ErrRegistryNotFound
}

func (m *memoryRegistryAdapter) CountActivePreviewsByTenant(_ context.Context, tenantRef string) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, p := range m.previews {
		if p.TenantRef == tenantRef && p.State != contracts.EnvironmentStateRetired {
			count++
		}
	}
	return count, nil
}

func (m *memoryRegistryAdapter) ListExpiredPreviews(_ context.Context, now time.Time) ([]contracts.EphemeralPreview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EphemeralPreview, 0)
	for _, p := range m.previews {
		if p.State != contracts.EnvironmentStateRetired && !p.ReapAt.After(now) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) SaveFlow(_ context.Context, f contracts.CrossEnvFlow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flows[f.ID] = f
	return nil
}

func (m *memoryRegistryAdapter) GetFlow(_ context.Context, id string) (contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.flows[id]
	if !ok {
		return contracts.CrossEnvFlow{}, adapters.ErrRegistryNotFound
	}
	return f, nil
}

func (m *memoryRegistryAdapter) ListFlowsByEnv(_ context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.CrossEnvFlow, 0)
	for _, f := range m.flows {
		if f.SourceEnv == envUID || f.TargetEnv == envUID {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) ListExpiringFlows(_ context.Context, warnBefore time.Time) ([]contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.CrossEnvFlow, 0)
	for _, f := range m.flows {
		if f.State == contracts.FlowStateActive && !f.ExpiresAt.After(warnBefore) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) ListActiveFlows(_ context.Context) ([]contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.CrossEnvFlow, 0)
	for _, f := range m.flows {
		if f.State == contracts.FlowStateActive || f.State == contracts.FlowStateExpiringWarned {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) SavePromotion(_ context.Context, p contracts.Promotion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.promotions[p.ID] = p
	return nil
}

func (m *memoryRegistryAdapter) GetPromotion(_ context.Context, id string) (contracts.Promotion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.promotions[id]
	if !ok {
		return contracts.Promotion{}, adapters.ErrRegistryNotFound
	}
	return p, nil
}

func (m *memoryRegistryAdapter) SaveAccessRequest(_ context.Context, a contracts.AccessRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accessReqs[a.ID] = a
	return nil
}

func (m *memoryRegistryAdapter) GetAccessRequest(_ context.Context, id string) (contracts.AccessRequest, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accessReqs[id]
	if !ok {
		return contracts.AccessRequest{}, adapters.ErrRegistryNotFound
	}
	return a, nil
}

func (m *memoryRegistryAdapter) ListAccessRequestsByEnv(_ context.Context, envUID string) ([]contracts.AccessRequest, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.AccessRequest, 0)
	for _, a := range m.accessReqs {
		if a.EnvUID == envUID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) SaveOperation(_ context.Context, op contracts.OperationLedgerEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.operations[op.IdempotencyKey] = op
	return nil
}

func (m *memoryRegistryAdapter) GetOperationByKey(_ context.Context, idempotencyKey string) (contracts.OperationLedgerEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	op, ok := m.operations[idempotencyKey]
	if !ok {
		return contracts.OperationLedgerEntry{}, adapters.ErrRegistryNotFound
	}
	return op, nil
}

func (m *memoryRegistryAdapter) AppendOutbox(_ context.Context, ev contracts.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.outbox = append(m.outbox, ev)
	return nil
}

func (m *memoryRegistryAdapter) ListOutbox(_ context.Context) ([]contracts.OutboxEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.OutboxEvent, len(m.outbox))
	copy(out, m.outbox)
	return out, nil
}

func (m *memoryRegistryAdapter) ListPendingOutbox(_ context.Context, limit int) ([]contracts.OutboxEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.OutboxEvent, 0)
	for _, ev := range m.outbox {
		if ev.PublishedAt == nil {
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) ListDryRunFlowsReadyToPromote(_ context.Context, now time.Time) ([]contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.CrossEnvFlow, 0)
	for _, f := range m.flows {
		if f.State == contracts.FlowStateDryRunSoak && f.SoakUntil != nil && !now.Before(*f.SoakUntil) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *memoryRegistryAdapter) AllocateRegionCIDR(_ context.Context, _, classRef, region, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := classRef + ":" + region
	if m.allocCIDRs[key] == nil {
		m.allocCIDRs[key] = make(map[string]bool)
	}
	cidr := adapters.NextFreeRegionCIDR(m.allocCIDRs[key], classRef, region)
	m.allocCIDRs[key][cidr] = true
	return cidr, nil
}

func (m *memoryRegistryAdapter) MarkOutboxPublished(_ context.Context, id string, publishedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.outbox {
		if m.outbox[i].ID == id {
			t := publishedAt
			m.outbox[i].PublishedAt = &t
			return nil
		}
	}
	return adapters.ErrRegistryNotFound
}

type failingPreviewCleanup struct {
	*memoryControlPlaneAdapter
	failID string
}

func (f *failingPreviewCleanup) CleanupPreviewEdgeResources(ctx context.Context, preview contracts.EphemeralPreview) error {
	if preview.ID == f.failID {
		return sharedErrors.NewDownstreamUnavailableError("dns/iap cleanup disabled")
	}
	return f.memoryControlPlaneAdapter.CleanupPreviewEdgeResources(ctx, preview)
}
