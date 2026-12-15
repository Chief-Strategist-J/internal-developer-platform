package tests

import (
	"context"
	"testing"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
)

func TestPreviewEdgeSettings_ValidatesAndKeepsTenantsApart(t *testing.T) {
	ctx := context.Background()
	svc := service.NewEnvironmentRegistryServiceWithDeps(nil, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	svc.SetEdgeSettingsStore(fakeEdgeStore{})
	for _, bad := range []contracts.EdgeSettings{{DNSProjectID: "other/../project"}, {DNSZone: "Zone!"}, {IAPBackendService: "a b"}} {
		if _, err := svc.SavePreviewEdgeSettings(ctx, "tenant-a", "admin", bad); err == nil {
			t.Fatalf("expected %+v to be rejected", bad)
		}
	}
	saved, err := svc.SavePreviewEdgeSettings(ctx, "tenant-a", "admin", contracts.EdgeSettings{DNSProjectID: " edge-project ", DNSZone: "previews"})
	if err != nil || saved.DNSProjectID != "edge-project" {
		t.Fatalf("save: %+v %v", saved, err)
	}
	if other, _ := svc.PreviewEdgeSettings(ctx, "tenant-b"); other != (contracts.EdgeSettings{}) {
		t.Fatalf("tenant-b must not see tenant-a settings: %+v", other)
	}
	merged := saved.Over(contracts.EdgeSettings{DNSZone: "from-config", IAPBackendService: "from-config"})
	if merged.DNSZone != "previews" || merged.IAPBackendService != "from-config" {
		t.Fatalf("saved values must win and empty ones fall back: %+v", merged)
	}
}

type fakeEdgeStore map[string]contracts.EdgeSettings

func (f fakeEdgeStore) LoadEdgeSettings(_ context.Context, tenantRef string) (contracts.EdgeSettings, error) {
	return f[tenantRef], nil
}

func (f fakeEdgeStore) SaveEdgeSettings(_ context.Context, tenantRef, _ string, in contracts.EdgeSettings) error {
	f[tenantRef] = in
	return nil
}
