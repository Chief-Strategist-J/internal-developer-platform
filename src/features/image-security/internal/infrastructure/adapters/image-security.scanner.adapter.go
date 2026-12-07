/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY MEMORY TEST ADAPTERS (V.3 role 09)

 1. Role:
    - Isolated in-memory adapters for unit testing rules, workflows, and REST handlers without live external dependencies.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type MemoryImageScannerAdapter struct {
	mu           sync.RWMutex
	cves         map[string][]contracts.VulnerabilityItem
	secrets      map[string][]contracts.EmbeddedSecretFinding
	sboms        map[string]contracts.SBOMAttestation
	offlineCache map[string]time.Time
}

func NewMemoryImageScannerAdapter() *MemoryImageScannerAdapter {
	return &MemoryImageScannerAdapter{
		cves:         make(map[string][]contracts.VulnerabilityItem),
		secrets:      make(map[string][]contracts.EmbeddedSecretFinding),
		sboms:        make(map[string]contracts.SBOMAttestation),
		offlineCache: make(map[string]time.Time),
	}
}

func (a *MemoryImageScannerAdapter) SetImageCVEs(digest string, items []contracts.VulnerabilityItem) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cves[digest] = items
	a.offlineCache[digest] = time.Now().UTC()
}

func (a *MemoryImageScannerAdapter) SetImageSecrets(digest string, secrets []contracts.EmbeddedSecretFinding) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.secrets[digest] = secrets
}

func (a *MemoryImageScannerAdapter) SetImageSBOM(digest string, sbom contracts.SBOMAttestation) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sboms[digest] = sbom
}

func (a *MemoryImageScannerAdapter) ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cves[digest], a.secrets[digest], nil
}

func (a *MemoryImageScannerAdapter) GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sbom, exists := a.sboms[digest]
	if !exists {
		return nil, errors.NewNotFoundError("SBOM attestation not found for digest")
	}
	return &sbom, nil
}

type MemoryRepositoryAdapter struct {
	mu          sync.RWMutex
	scans       map[string]contracts.StoredScanRecord
	waivers     map[string]contracts.SecurityExceptionWaiver
	inventory   map[string]contracts.RuntimeDigestInventoryEntry
	vex         map[string][]contracts.VEXStatement
	quarantines map[string]string
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{
		scans:       make(map[string]contracts.StoredScanRecord),
		waivers:     make(map[string]contracts.SecurityExceptionWaiver),
		inventory:   make(map[string]contracts.RuntimeDigestInventoryEntry),
		vex:         make(map[string][]contracts.VEXStatement),
		quarantines: make(map[string]string),
	}
}

func (a *MemoryRepositoryAdapter) GetActiveWaiver(ctx context.Context, tenantID string, imageDigest string, cveID string) (*contracts.SecurityExceptionWaiver, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	w, ok := a.waivers[tenantID+":"+imageDigest+":"+cveID]
	if !ok || w.ExpiresAt.Before(time.Now().UTC()) {
		return nil, nil
	}
	return &w, nil
}

func (a *MemoryRepositoryAdapter) SaveWaiver(ctx context.Context, tenantID string, imageDigest string, waiver contracts.SecurityExceptionWaiver) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.waivers[tenantID+":"+imageDigest+":"+waiver.CVEID] = waiver
	return nil
}

func (a *MemoryRepositoryAdapter) SaveScanRecord(ctx context.Context, record contracts.StoredScanRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.scans[record.TenantID+":"+record.ImageDigest] = record
	return nil
}

func (a *MemoryRepositoryAdapter) GetLatestScanByDigest(ctx context.Context, tenantID string, imageDigest string) (*contracts.StoredScanRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	r, ok := a.scans[tenantID+":"+imageDigest]
	if !ok {
		return nil, nil
	}
	return &r, nil
}

func (a *MemoryRepositoryAdapter) UpsertRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.inventory[entry.TenantID+":"+entry.ClusterID+":"+entry.Namespace+":"+entry.WorkloadName+":"+string(entry.Slot)] = entry
	return nil
}

func (a *MemoryRepositoryAdapter) ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]contracts.RuntimeDigestInventoryEntry, 0)
	for _, entry := range a.inventory {
		if entry.TenantID == tenantID {
			out = append(out, entry)
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]contracts.RuntimeDigestInventoryEntry, 0)
	for _, entry := range a.inventory {
		if entry.TenantID == tenantID && entry.ImageDigest == digest {
			out = append(out, entry)
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) SaveVEXStatement(_ context.Context, tenantID string, stmt contracts.VEXStatement) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := tenantID + ":" + stmt.TargetDigest
	a.vex[key] = append(a.vex[key], stmt)
	return nil
}

func (a *MemoryRepositoryAdapter) ListActiveVEXByDigest(_ context.Context, tenantID string, imageDigest string) ([]contracts.VEXStatement, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	now := time.Now().UTC()
	out := make([]contracts.VEXStatement, 0)
	for _, st := range a.vex[tenantID+":"+imageDigest] {
		if st.ExpiresAt.After(now) {
			out = append(out, st)
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) QuarantineDigest(_ context.Context, req contracts.QuarantineRequest) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.quarantines[req.TenantID+":"+req.ImageDigest] = req.Reason
	return nil
}

func (a *MemoryRepositoryAdapter) IsDigestQuarantined(_ context.Context, tenantID, imageDigest string) (bool, string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	reason, ok := a.quarantines[tenantID+":"+imageDigest]
	return ok, reason, nil
}
