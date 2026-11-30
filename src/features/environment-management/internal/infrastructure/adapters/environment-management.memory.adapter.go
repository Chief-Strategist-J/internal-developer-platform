/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT MEMORY ADAPTERS (V.3 role 09)

 1. Role:
    - Isolated in-memory adapters for unit testing project onboarding without live GCP or Postgres.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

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
	mu             sync.RWMutex
	Existing       map[string]bool
	EnabledAPIs    map[string][]string
	LinkedBilling  map[string]string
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
