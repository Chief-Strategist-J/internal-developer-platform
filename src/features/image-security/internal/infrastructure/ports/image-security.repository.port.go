/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY PORTS (V.3 role 08)

 1. Role:
    - Defines outbound ports for OCI vulnerability/SBOM scanning, attestation verification,
    security waivers, scan ledger persistence, and runtime digest inventory.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/image-security/internal/contracts"
)

type ImageSecurityScannerPort interface {
	ScanImage(ctx context.Context, repository string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error)
	GetSBOMAttestation(ctx context.Context, digest string) (*contracts.SBOMAttestation, error)
}

type AttestationVerifierPort interface {
	VerifyImageAttestation(ctx context.Context, repository string, digest string) (contracts.AttestationVerifyResult, error)
}

type SecurityWaiverRepositoryPort interface {
	GetActiveWaiver(ctx context.Context, tenantID string, imageDigest string, cveID string) (*contracts.SecurityExceptionWaiver, error)
	SaveWaiver(ctx context.Context, tenantID string, imageDigest string, waiver contracts.SecurityExceptionWaiver) error
}

type ImageScanRepositoryPort interface {
	SaveScanRecord(ctx context.Context, record contracts.StoredScanRecord) error
	GetLatestScanByDigest(ctx context.Context, tenantID string, imageDigest string) (*contracts.StoredScanRecord, error)
}

type RuntimeInventoryRepositoryPort interface {
	UpsertRuntimeInventory(ctx context.Context, entry contracts.RuntimeDigestInventoryEntry) error
	ListAllRuntimeInventory(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error)
	ListRuntimeInventory(ctx context.Context, tenantID string) ([]contracts.RuntimeDigestInventoryEntry, error)
	PageRuntimeInventory(ctx context.Context, tenantID string, lastID string, limit int) ([]contracts.RuntimeDigestInventoryEntry, error)
	FindWorkloadsByDigest(ctx context.Context, tenantID string, digest string) ([]contracts.RuntimeDigestInventoryEntry, error)
}

type DigestVEXRepositoryPort interface {
	SaveVEXStatement(ctx context.Context, tenantID string, stmt contracts.VEXStatement) error
	ListActiveVEXByDigest(ctx context.Context, tenantID string, imageDigest string) ([]contracts.VEXStatement, error)
}

type DigestQuarantineRepositoryPort interface {
	QuarantineDigest(ctx context.Context, req contracts.QuarantineRequest) error
	IsDigestQuarantined(ctx context.Context, tenantID, imageDigest string) (bool, string, error)
}
