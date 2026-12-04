/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT MEMORY ADAPTERS (V.3 role 11)

 1. Role:
    - Isolated in-memory adapters for unit testing project onboarding, control-plane WIF/PR/PAM/drift,
      and deterministic ClockPort / IDGeneratorPort implementations.
 2. Invariants:
    - Zero inline comments below this header; <= 30 lines per function.
*/
package adapters

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

type UUIDGenerator struct{}

func (UUIDGenerator) NewID() string { return uuid.NewString() }

type MemoryRepositoryAdapter struct {
	mu       sync.RWMutex
	projects map[string]contracts.TenantProjectRecord
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{projects: make(map[string]contracts.TenantProjectRecord)}
}

func (a *MemoryRepositoryAdapter) SaveProject(ctx context.Context, rec contracts.TenantProjectRecord, fromStatus contracts.OnboardingStatus, reason string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.projects[rec.TenantID+":"+rec.GCPProjectID] = rec
	return nil
}

func (a *MemoryRepositoryAdapter) GetProject(ctx context.Context, tenantID string, gcpProjectID string) (*contracts.TenantProjectRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, ok := a.projects[tenantID+":"+gcpProjectID]
	if !ok {
		return nil, nil
	}
	return &rec, nil
}

func (a *MemoryRepositoryAdapter) ListProjects(ctx context.Context, tenantID string) ([]contracts.TenantProjectRecord, error) {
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

type MemoryProjectProvisionerAdapter struct {
	mu            sync.RWMutex
	Existing      map[string]bool
	EnabledAPIs   map[string][]string
	LinkedBilling map[string]string
}

func NewMemoryProjectProvisionerAdapter() *MemoryProjectProvisionerAdapter {
	return &MemoryProjectProvisionerAdapter{
		Existing:      make(map[string]bool),
		EnabledAPIs:   make(map[string][]string),
		LinkedBilling: make(map[string]string),
	}
}

func (a *MemoryProjectProvisionerAdapter) CreateProject(ctx context.Context, projectID string, parentResource string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Existing[projectID] = true
	return nil
}

func (a *MemoryProjectProvisionerAdapter) VerifyExistingProject(ctx context.Context, projectID string) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.Existing[projectID] {
		return errors.NewNotFoundError("existing GCP project not found or orchestrator lacks IAM permissions")
	}
	return nil
}

func (a *MemoryProjectProvisionerAdapter) LinkBillingAccount(ctx context.Context, projectID string, billingAccountID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.LinkedBilling[projectID] = billingAccountID
	return nil
}

func (a *MemoryProjectProvisionerAdapter) BatchEnableAPIs(ctx context.Context, projectID string, apis []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.EnabledAPIs[projectID] = append([]string(nil), apis...)
	return nil
}

type MemoryControlPlaneAdapter struct {
	mu              sync.RWMutex
	CommittedPRs    map[string]string
	PAMGrants       map[string]int64
	AppliedFlows    map[string][]string
	RevokedFlows    map[string]bool
	ExecutedSteps   []string
	PublishedEvents []contracts.OutboxEvent
	DriftResults    map[string]contracts.TerraformDriftResult
	PostureOverride *contracts.PostureCheckInput
	AuditOverride   *contracts.AdoptionAuditInput
	Disabled        bool
}

func NewMemoryControlPlaneAdapter() *MemoryControlPlaneAdapter {
	return &MemoryControlPlaneAdapter{
		CommittedPRs: make(map[string]string),
		PAMGrants:    make(map[string]int64),
		AppliedFlows: make(map[string][]string),
		RevokedFlows: make(map[string]bool),
		DriftResults: make(map[string]contracts.TerraformDriftResult),
	}
}

func (m *MemoryControlPlaneAdapter) ExchangeSTSToken(_ context.Context, audience, subjectToken string) (string, error) {
	if m.Disabled || audience == "" || subjectToken == "" {
		return "", errors.NewDownstreamUnavailableError("sts exchange unavailable or invalid")
	}
	return "sts-federated-token", nil
}

func (m *MemoryControlPlaneAdapter) ImpersonateServiceAccount(_ context.Context, authToken, saEmail string, lifetimeSeconds int64) (string, error) {
	if m.Disabled || authToken == "" || saEmail == "" || lifetimeSeconds <= 0 {
		return "", errors.NewDownstreamUnavailableError("impersonation unavailable or invalid")
	}
	return "short-lived-access-token", nil
}

func (m *MemoryControlPlaneAdapter) VerifyPosture(_ context.Context, _ string, _ string, _ string) (contracts.PostureCheckInput, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.PostureCheckInput{}, errors.NewDownstreamUnavailableError("control-plane verifier disabled")
	}
	if m.PostureOverride != nil {
		return *m.PostureOverride, nil
	}
	return contracts.PostureCheckInput{
		ProjectExists:     true,
		BillingLinked:     true,
		EnabledAPIs:       contracts.DefaultRequiredGCPAPIs,
		OrgPoliciesValid:  true,
		DenyPoliciesValid: true,
		SharedVPCAttached: true,
		HasExternalIPs:    false,
		PerimeterEnforced: true,
		AuditSinksActive:  true,
	}, nil
}

func (m *MemoryControlPlaneAdapter) AuditProject(_ context.Context, _ string, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.AdoptionAuditInput{}, errors.NewDownstreamUnavailableError("control-plane audit disabled")
	}
	if m.AuditOverride != nil {
		return *m.AuditOverride, nil
	}
	return contracts.AdoptionAuditInput{
		ParentFolderID:    expectedFolder,
		BillingAccountID:  expectedBilling,
		ExpectedBillingID: expectedBilling,
	}, nil
}

func (m *MemoryControlPlaneAdapter) CommitTerraformAndOpenPR(_ context.Context, stackName, branchName, renderedJSON string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return "", errors.NewDownstreamUnavailableError("git-host disabled")
	}
	prURL := fmt.Sprintf("https://git.internal/pulls/%s/%s", stackName, branchName)
	m.CommittedPRs[stackName] = renderedJSON
	return prURL, nil
}

func (m *MemoryControlPlaneAdapter) TriggerTerraformDrift(_ context.Context, stackName string) (contracts.TerraformDriftResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.Disabled {
		return contracts.TerraformDriftResult{}, errors.NewDownstreamUnavailableError("ci-runner disabled")
	}
	if d, ok := m.DriftResults[stackName]; ok {
		return d, nil
	}
	return contracts.TerraformDriftResult{Stack: stackName, ExitCode: 0, DriftDetected: false, ActionRequired: "NONE"}, nil
}

func (m *MemoryControlPlaneAdapter) RequestPAMGrant(_ context.Context, envUID string, req contracts.CreateAccessRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return errors.NewDownstreamUnavailableError("pam disabled")
	}
	m.PAMGrants[envUID+":"+req.Requester] = req.DurationSeconds
	return nil
}

func (m *MemoryControlPlaneAdapter) ApplyFlowControls(_ context.Context, flow contracts.CrossEnvFlow, perimeterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return errors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	m.AppliedFlows[flow.ID] = []string{perimeterID, string(flow.Kind)}
	delete(m.RevokedFlows, flow.ID)
	return nil
}

func (m *MemoryControlPlaneAdapter) RevokeFlowControls(_ context.Context, flow contracts.CrossEnvFlow, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return errors.NewDownstreamUnavailableError("flow control plane disabled")
	}
	delete(m.AppliedFlows, flow.ID)
	m.RevokedFlows[flow.ID] = true
	return nil
}

func (m *MemoryControlPlaneAdapter) ExecuteStep(_ context.Context, targetID, stepID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return errors.NewDownstreamUnavailableError("step executor disabled")
	}
	m.ExecutedSteps = append(m.ExecutedSteps, targetID+":"+stepID)
	return nil
}

func (m *MemoryControlPlaneAdapter) PublishAlertEvent(_ context.Context, ev contracts.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Disabled {
		return errors.NewDownstreamUnavailableError("outbox publisher disabled")
	}
	m.PublishedEvents = append(m.PublishedEvents, ev)
	return nil
}
