/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES RULES & STATE MACHINE TESTS

 1. Role:
    - Unit tests all 3 state machines (TemplateVersionStatus, ScaffoldRequestStatus, UpgradePRStatus)
      and all domain rules (§2 Golden Path, §3 Publishing Gates, §4 Parameter/Injection/Path, §5 Upgrades).
 2. Invariants:
    - Hermetic, deterministic, zero I/O, zero comments below package, <= 30 lines per func.
*/
package tests

import (
	"testing"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
)

func TestMachines_TemplateVersionLifecycle(t *testing.T) {
	if _, err := machines.TransitionTemplateVersion(contracts.TemplateStatusDraft, machines.EventPublishTemplate, false); err == nil {
		t.Fatal("expected publish to fail when gates failed")
	}
	s, err := machines.TransitionTemplateVersion(contracts.TemplateStatusDraft, machines.EventPublishTemplate, true)
	if err != nil || s != contracts.TemplateStatusActive {
		t.Fatalf("expected ACTIVE, got %s err=%v", s, err)
	}
	s, err = machines.TransitionTemplateVersion(s, machines.EventDeprecateTemplate, true)
	if err != nil || s != contracts.TemplateStatusDeprecated {
		t.Fatalf("expected DEPRECATED, got %s err=%v", s, err)
	}
	s, err = machines.TransitionTemplateVersion(s, machines.EventYankTemplate, true)
	if err != nil || s != contracts.TemplateStatusYanked {
		t.Fatalf("expected YANKED, got %s err=%v", s, err)
	}
	if _, err := machines.TransitionTemplateVersion(s, machines.EventDeprecateTemplate, true); err == nil {
		t.Fatal("expected terminal YANKED state to reject transitions")
	}
}

func TestMachines_ScaffoldAndUpgradeStates(t *testing.T) {
	s, err := machines.TransitionScaffoldState(contracts.ScaffoldStatusPending, machines.EventScaffoldValidate)
	if err != nil || s != contracts.ScaffoldStatusValidated {
		t.Fatalf("expected VALIDATED, got %s err=%v", s, err)
	}
	if _, err := machines.TransitionScaffoldState(contracts.ScaffoldStatusPending, machines.EventScaffoldCreateRepo); err == nil {
		t.Fatal("expected illegal skip from PENDING to CREATE_REPO to fail")
	}
	u, err := machines.TransitionUpgradeState(contracts.UpgradeStatusPending, machines.EventOpenConflictPR)
	if err != nil || u != contracts.UpgradeStatusNeedsManualResolution {
		t.Fatalf("expected NEEDS_MANUAL_RESOLUTION, got %s err=%v", u, err)
	}
	if _, err := machines.TransitionUpgradeState(u, machines.EventMergeUpgradePR); err == nil {
		t.Fatal("expected unresolved conflict PR to reject direct merge")
	}
}

func TestRules_PublishingGatesAndEdgeCases(t *testing.T) {
	cfg := testPolicyConfig()
	tpl := compliantTemplateInput()
	if err := rules.EvaluatePublishGates(tpl, cfg); err != nil {
		t.Fatalf("compliant template failed publish gates: %v", err)
	}
	badURL := tpl
	badURL.RepoURL = "https://bot:ghp_secret123@git.internal/repo.git"
	if err := rules.EvaluatePublishGates(badURL, cfg); err == nil {
		t.Fatal("expected E-10 embedded credential URL to be rejected")
	}
	overlap := tpl
	overlap.PeerTemplatePaths = []string{"deploy/base"}
	if err := rules.EvaluatePublishGates(overlap, cfg); err == nil {
		t.Fatal("expected E-14 overlapping owned paths to be rejected")
	}
	unsafe := tpl
	unsafe.RequestedUnsafe = []string{"shell-task"}
	if err := rules.EvaluatePublishGates(unsafe, cfg); err == nil {
		t.Fatal("expected unallowlisted unsafe feature to be rejected")
	}
}

func TestRules_ParameterInjectionAndPathContainment(t *testing.T) {
	cfg := testPolicyConfig()
	tpl := compliantTemplateInput()
	tpl.Status = contracts.TemplateStatusActive
	cmd := contracts.InstantiateCommand{
		TenantID: "tenant-alpha", ServiceName: "orders-api", Namespace: "orders-prod",
		OwnerGroup: "payments-team", CallerGroups: []string{"payments-team"},
		Answers: []contracts.TemplateAnswer{
			{Key: "serviceName", Value: "orders-api; rm -rf /"},
			{Key: "ownerGroup", Value: "{{.Secret}}"},
		},
	}
	if err := rules.AuthorizeTemplateInstantiation(tpl, cmd); err != nil {
		t.Fatalf("expected authz pass, got %v", err)
	}
	if err := rules.ValidateScaffoldParameters(tpl, cmd, cfg); err == nil {
		t.Fatal("expected E-01/E-02 injection answers to fail")
	}
	badPath := []contracts.RenderedFile{{Path: "../../etc/passwd", Content: "x"}}
	if err := rules.ValidateOutputPathContainment(badPath, cfg); err == nil {
		t.Fatal("expected E-03 traversal path to fail")
	}
	symlink := []contracts.RenderedFile{{Path: "app/link", Content: "x", IsSymlink: true, LinkDest: "/etc/shadow"}}
	if err := rules.ValidateOutputPathContainment(symlink, cfg); err == nil {
		t.Fatal("expected E-03 symlink to fail")
	}
}

func TestRules_GoldenPathAndUpgradeOrdering(t *testing.T) {
	ev := compliantEvidence()
	ev.StaticReplicasPresent = true
	if err := rules.EvaluateGoldenPathCompliance(contracts.VariantStateless, ev); err == nil {
		t.Fatal("expected GIT-03 static replicas with autoscaler to fail")
	}
	statefulEv := compliantEvidence()
	if err := rules.EvaluateGoldenPathCompliance(contracts.VariantStateful, statefulEv); err == nil {
		t.Fatal("expected STO-02/03 stateful variant without retention/backup to fail")
	}
	if err := rules.ValidatePolicyDrivenOrdering(contracts.UpgradeBatchCommand{
		Class: contracts.UpgradeClassPolicyDriven, PolicyPromoted: true, TemplateFixedPre: false,
	}); err == nil {
		t.Fatal("expected E-12 policy promotion before template fix to fail")
	}
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if dl := rules.ComputeUpgradeSLADeadline(contracts.UpgradeClassSecurity, now, testPolicyConfig()); dl.Sub(now) != 72*time.Hour {
		t.Fatalf("unexpected security SLA deadline: %v", dl)
	}
}
