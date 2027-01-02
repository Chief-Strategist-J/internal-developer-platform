/*
ALGORITHM & ARCHITECTURE BLUEPRINT: REGION AND STATUS PAGE PORTS (V.3 role 10)

 1. Role:
    - Store of probe regions, region results, status pages and share links.
 2. Invariants:
    - Tenant scoped, except ResolveLink which finds the tenant of an unexpired token as the worker role. Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type RegionStore interface {
	Regions(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.ProbeRegion, error)
	Region(ctx context.Context, tenantID, id string) (contracts.ProbeRegion, error)
	InsertRegion(ctx context.Context, tenantID string, region contracts.ProbeRegion, limit int, audit contracts.AuditEntry) error
	DeleteRegion(ctx context.Context, tenantID, id string, expected int64, audit contracts.AuditEntry) error
	AddRegionResult(ctx context.Context, tenantID string, result contracts.RegionResult) error
	RegionSamples(ctx context.Context, tenantID string, hourAgo, weekAgo time.Time) ([]contracts.RegionSample, error)
}

type StatusPageStore interface {
	Pages(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.StatusPage, error)
	Page(ctx context.Context, tenantID, id string) (contracts.StatusPage, error)
	InsertPage(ctx context.Context, tenantID string, page contracts.StatusPage, limit int, audit contracts.AuditEntry) error
	UpdatePage(ctx context.Context, tenantID string, page contracts.StatusPage, expected int64, audit contracts.AuditEntry) error
	DeletePage(ctx context.Context, tenantID, id string, expected int64, audit contracts.AuditEntry) error
	Links(ctx context.Context, tenantID, pageID, afterID string, limit int) ([]contracts.ShareLink, error)
	InsertLink(ctx context.Context, tenantID string, link contracts.ShareLink, tokenHash []byte, audit contracts.AuditEntry) error
	RevokeLink(ctx context.Context, tenantID, pageID, linkID string, audit contracts.AuditEntry) error
	ResolveLink(ctx context.Context, tokenHash []byte) (tenantID, pageID string, err error)
}

// RegionProber asks the runner at endpoint to run one check.
type RegionProber interface {
	Probe(ctx context.Context, endpoint, secret string, request contracts.ProbeRequest) (contracts.ProbeResponse, error)
}
