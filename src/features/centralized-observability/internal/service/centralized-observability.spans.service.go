/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OPERATIONS SERVICE SPANS (V.3 role 10)

 1. Role:
    - Opens one span around each region, status page, tenant settings and latency use case.
 2. Invariants:
    - No logic. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *OperationsService) ListRegions(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.ProbeRegion, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.list_regions", func(ctx context.Context) ([]contracts.ProbeRegion, error) {
		return s.listRegions(ctx, tenantID, afterID, limit)
	})
}

func (s *OperationsService) CreateRegion(ctx context.Context, who Actor, limit int, spec contracts.ProbeRegionSpec) (contracts.ProbeRegion, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.create_region", func(ctx context.Context) (contracts.ProbeRegion, error) {
		return s.createRegion(ctx, who, limit, spec)
	})
}

func (s *OperationsService) DeleteRegion(ctx context.Context, who Actor, id string, expected int64) error {
	return instrument.Span(ctx, contracts.FeatureName+".service.delete_region", func(ctx context.Context) error { return s.deleteRegion(ctx, who, id, expected) })
}

func (s *OperationsService) Regions(ctx context.Context, tenantID string) (contracts.RegionReport, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.regions", func(ctx context.Context) (contracts.RegionReport, error) {
		return s.regions(ctx, tenantID)
	})
}

func (s *OperationsService) ListPages(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.StatusPage, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.list_pages", func(ctx context.Context) ([]contracts.StatusPage, error) {
		return s.listPages(ctx, tenantID, afterID, limit)
	})
}

func (s *OperationsService) CreatePage(ctx context.Context, who Actor, access ViewAccess, spec contracts.StatusPageSpec) (contracts.StatusPage, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.create_page", func(ctx context.Context) (contracts.StatusPage, error) {
		return s.createPage(ctx, who, access, spec)
	})
}

func (s *OperationsService) ReplacePage(ctx context.Context, who Actor, access ViewAccess, next contracts.StatusPage) (contracts.StatusPage, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.replace_page", func(ctx context.Context) (contracts.StatusPage, error) {
		return s.replacePage(ctx, who, access, next)
	})
}

func (s *OperationsService) DeletePage(ctx context.Context, who Actor, access ViewAccess, id string, expected int64) error {
	return instrument.Span(ctx, contracts.FeatureName+".service.delete_page", func(ctx context.Context) error { return s.deletePage(ctx, who, access, id, expected) })
}

func (s *OperationsService) ListLinks(ctx context.Context, access ViewAccess, q contracts.LinkQuery) ([]contracts.ShareLink, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.list_links", func(ctx context.Context) ([]contracts.ShareLink, error) {
		return s.listLinks(ctx, access, q)
	})
}

func (s *OperationsService) CreateLink(ctx context.Context, who Actor, access ViewAccess, pageID string, spec contracts.ShareLinkSpec) (contracts.ShareLink, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.create_link", func(ctx context.Context) (contracts.ShareLink, error) {
		return s.createLink(ctx, who, access, pageID, spec)
	})
}

func (s *OperationsService) RevokeLink(ctx context.Context, who Actor, access ViewAccess, pageID, linkID string) error {
	return instrument.Span(ctx, contracts.FeatureName+".service.revoke_link", func(ctx context.Context) error { return s.revokeLink(ctx, who, access, pageID, linkID) })
}

func (s *OperationsService) PageView(ctx context.Context, tenantID, pageID string) (contracts.StatusView, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.page_view", func(ctx context.Context) (contracts.StatusView, error) {
		return s.pageView(ctx, tenantID, pageID)
	})
}

func (s *OperationsService) SharedView(ctx context.Context, token string) (contracts.StatusView, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.shared_view", func(ctx context.Context) (contracts.StatusView, error) {
		return s.sharedView(ctx, token)
	})
}

func (s *OperationsService) TelemetryAddresses(ctx context.Context, tenantID string) (contracts.TelemetryAddresses, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.telemetry_addresses", func(ctx context.Context) (contracts.TelemetryAddresses, error) {
		return s.telemetryAddresses(ctx, tenantID)
	})
}

func (s *OperationsService) SaveTelemetryAddresses(ctx context.Context, who Actor, ifMatch string, in contracts.TelemetryAddressesInput, allowed []string) (contracts.TelemetryAddresses, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.save_telemetry_addresses", func(ctx context.Context) (contracts.TelemetryAddresses, error) {
		return s.saveTelemetryAddresses(ctx, who, ifMatch, in, allowed)
	})
}

func (s *OperationsService) CheckDefaults(ctx context.Context, tenantID string) (contracts.CheckDefaults, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.check_defaults", func(ctx context.Context) (contracts.CheckDefaults, error) {
		return s.checkDefaults(ctx, tenantID)
	})
}

func (s *OperationsService) SaveCheckDefaults(ctx context.Context, who Actor, ifMatch string, in contracts.CheckDefaultsInput) (contracts.CheckDefaults, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.save_check_defaults", func(ctx context.Context) (contracts.CheckDefaults, error) {
		return s.saveCheckDefaults(ctx, who, ifMatch, in)
	})
}

func (s *OperationsService) AdoptServerChecks(ctx context.Context) error {
	return instrument.Span(ctx, contracts.FeatureName+".service.adopt_server_checks", func(ctx context.Context) error { return s.adoptServerChecks(ctx) })
}

func (s *OperationsService) Latency(ctx context.Context, tenantID, rangeName, serviceName string) (contracts.LatencyReport, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.latency", func(ctx context.Context) (contracts.LatencyReport, error) {
		return s.latency(ctx, tenantID, rangeName, serviceName)
	})
}
