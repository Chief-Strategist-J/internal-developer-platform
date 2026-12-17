/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SETTINGS TESTS (V.3 role 04)

 1. Role:
    - Verifies the requirement items, the tenant override over the platform default, prefix validation, optimistic versioning and the failure guides over the real Postgres store.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
)

func settingItem(view contracts.BuildSettingsView, key string) contracts.SettingItem {
	for _, it := range view.Items {
		if it.Key == key {
			return it
		}
	}
	return contracts.SettingItem{}
}

func settingsService(env *doEnv, prefix string) *service.DeploymentOrchestratorService {
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, &pbRollout{})
	svc.WithBuild(&fakeBuilder{}, nil, nil, pbGate{admit: true}, service.BuildSettings{
		ServerEnabled: true, ServerExecutor: contracts.BuildExecutorHost, ImageRepositoryPrefix: prefix, BatchSize: 1,
		ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour,
	})
	return svc
}

func TestDOBuildSettingsEveryItemExplainsWhyAndHowToFixDO_BUILD_SERVER_DISABLED(t *testing.T) {
	env := newEnv(t)
	view := settingsService(env, "").BuildSettingsView(context.Background(), env.tenant("a"))
	if len(view.Items) == 0 || len(view.Guides) == 0 {
		t.Fatalf("view = %+v", view)
	}
	for _, it := range view.Items {
		if it.Why == "" || it.Fix == "" || it.Level == "" || (!it.Editable && it.ReadOnlyReason == "") {
			t.Fatalf("item %s is missing guidance: %+v", it.Key, it)
		}
	}
	prefix := settingItem(view, contracts.SettingKeyImagePrefix)
	if prefix.Met || prefix.Source != contracts.SettingSourceUnset || !prefix.Editable || prefix.Level != contracts.SettingLevelCritical {
		t.Fatalf("prefix item = %+v", prefix)
	}
}

func TestDOBuildSettingsTenantPrefixOverridesPlatformDefaultAndIsolatesDO_BUILD_SERVER_DISABLED(t *testing.T) {
	env := newEnv(t)
	svc := settingsService(env, "platform-default")
	ctx := context.Background()
	if got := settingItem(svc.BuildSettingsView(ctx, env.tenant("a")), contracts.SettingKeyImagePrefix); got.Value != "platform-default" || got.Source != contracts.SettingSourcePlatform {
		t.Fatalf("before save = %+v", got)
	}
	view, err := svc.UpdateBuildSettings(ctx, env.tenant("a"), contracts.UpdateBuildSettingsRequest{ImageRepositoryPrefix: "idp-local", Version: 0})
	if err != nil || view.Version != 1 {
		t.Fatalf("save: version=%d err=%v", view.Version, err)
	}
	if got := settingItem(view, contracts.SettingKeyImagePrefix); got.Value != "idp-local" || got.Source != contracts.SettingSourceTenant || !got.Met {
		t.Fatalf("after save = %+v", got)
	}
	if other := settingItem(svc.BuildSettingsView(ctx, env.tenant("b")), contracts.SettingKeyImagePrefix); other.Value != "platform-default" {
		t.Fatalf("another tenant must keep the platform default, got %+v", other)
	}
}

func TestDOBuildSettingsRejectBadPrefixAndStaleVersionDO_BUILD_SERVER_DISABLED(t *testing.T) {
	env := newEnv(t)
	svc := settingsService(env, "")
	ctx := context.Background()
	for _, bad := range []string{"", "Has Space", "UPPER", "/leading", "trailing/", "a/../b"} {
		if _, err := svc.UpdateBuildSettings(ctx, env.tenant("a"), contracts.UpdateBuildSettingsRequest{ImageRepositoryPrefix: bad}); err == nil {
			t.Fatalf("prefix %q must be refused", bad)
		}
	}
	if _, err := svc.UpdateBuildSettings(ctx, env.tenant("a"), contracts.UpdateBuildSettingsRequest{ImageRepositoryPrefix: "idp-local"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.UpdateBuildSettings(ctx, env.tenant("a"), contracts.UpdateBuildSettingsRequest{ImageRepositoryPrefix: "other", Version: 0})
	if err == nil || !strings.Contains(err.Error(), contracts.MsgSettingsStale) {
		t.Fatalf("a stale version must say so, got %v", err)
	}
}

func TestDOFailureGuidesCoverTheImageGateNamespaceFailureDO_BUILD_IMAGE_GATE(t *testing.T) {
	for _, g := range contracts.BuildFailureGuides() {
		if g.Match == "" || g.Title == "" || g.Why == "" || g.Fix == "" {
			t.Fatalf("incomplete guide %+v", g)
		}
	}
	found := false
	for _, g := range contracts.BuildFailureGuides() {
		found = found || (strings.Contains("BLOCKED namespace must not be empty", g.Match) && g.Stage == "image_gate")
	}
	if !found {
		t.Fatal("the image gate namespace failure has no guide")
	}
}
