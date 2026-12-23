/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES ORCHESTRATOR SERVICE TESTS

 1. Role:
    - Tests ServiceTemplatesService end-to-end across PublishTemplate, InstantiateService,
    ObserveWorkloadHandoff, TriggerFleetUpgrade, ResolveUpgradePR, and BuildModule fail-closed.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	servicetemplates "internal-developer-platform/src/features/service-templates"
	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"testing"
)

func TestModule_BuildModuleFailsClosedWithoutDB(t *testing.T) {
	if _, err := servicetemplates.BuildModule(servicetemplates.ModuleDeps{PolicyConfig: testPolicyConfig()}); err == nil {
		t.Fatal("expected BuildModule to fail closed when DB is nil")
	}
}

func buildSampleInstantiateCmd(tplVerID string, serviceName string) contracts.InstantiateCommand {
	return contracts.InstantiateCommand{
		TenantID: "tenant-alpha", TemplateVerID: tplVerID, ServiceName: serviceName,
		Namespace: serviceName + "-prod", OwnerGroup: "payments-team", RequestedBy: "dev-alice",
		CallerGroups: []string{"payments-team"}, CostCenter: "cc-payments", Environment: "prod",
		ImageRef:        "registry.internal/app@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Answers:         []contracts.TemplateAnswer{{Key: "serviceName", Value: serviceName}, {Key: "ownerGroup", Value: "payments-team"}},
		BotSigningKeyID: "bot-key-1",
	}
}
