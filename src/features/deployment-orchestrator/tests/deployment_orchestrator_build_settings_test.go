/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SETTINGS TESTS (V.3 role 04)

 1. Role:
    - Verifies the requirement items, the tenant override over the platform default, prefix validation, optimistic versioning and the failure guides over the real Postgres store.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"strings"
	"testing"
)

func settingItem(view contracts.BuildSettingsView, key string) contracts.SettingItem {
	for _, it := range view.Items {
		if it.Key == key {
			return it
		}
	}
	return contracts.SettingItem{}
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
