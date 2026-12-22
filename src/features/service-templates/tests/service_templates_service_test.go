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
	"context"
	"testing"

	servicetemplates "internal-developer-platform/src/features/service-templates"
	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/machines"
	"internal-developer-platform/src/features/service-templates/internal/service"
)

func TestModule_BuildModuleFailsClosedWithoutDB(t *testing.T) {
	if _, err := servicetemplates.BuildModule(servicetemplates.ModuleDeps{PolicyConfig: testPolicyConfig()}); err == nil {
		t.Fatal("expected BuildModule to fail closed when DB is nil")
	}
}

func TestService_PublishInstantiateAndWorkloadReady(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	pub, err := h.svc.PublishTemplate(ctx, compliantTemplateInput())
	if err != nil || pub.Status != contracts.TemplateStatusActive {
		t.Fatalf("publish failed: %+v err=%v", pub, err)
	}
	req, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(pub.ID, "orders-api"))
	if err != nil || req.Status != contracts.ScaffoldStatusScaffolded {
		t.Fatalf("instantiate failed: %+v err=%v", req, err)
	}
	replay, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(pub.ID, "orders-api"))
	if err != nil || replay.ID != req.ID || h.workload.calls != 1 {
		t.Fatalf("expected idempotent replay without second workload handoff: calls=%d err=%v", h.workload.calls, err)
	}
	ready, err := h.svc.ObserveWorkloadHandoff(ctx, service.ObserveWorkloadInput{
		TenantID: "tenant-alpha", ScaffoldID: req.ID, Ready: true, ExpectedVersion: req.Version,
	})
	if err != nil || ready.Status != contracts.ScaffoldStatusFirstDeployReady {
		t.Fatalf("expected FIRST_DEPLOY_READY, got %+v err=%v", ready, err)
	}
	if _, err := h.svc.ObserveWorkloadHandoff(ctx, service.ObserveWorkloadInput{
		TenantID: "tenant-alpha", ScaffoldID: req.ID, Ready: true, ExpectedVersion: 1,
	}); err == nil {
		t.Fatal("expected stale expectedVersion to fail with precondition error")
	}
}

func TestService_WorkloadRejectMarksPendingArchive(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	pub, err := h.svc.PublishTemplate(ctx, compliantTemplateInput())
	if err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	h.workload.reject = true
	if _, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(pub.ID, "rejected-svc")); err == nil {
		t.Fatal("expected workload rejection error")
	}
	scaffolds := h.repo.scaffolds
	for _, s := range scaffolds {
		if s.ServiceName == "rejected-svc" && s.Status != contracts.ScaffoldStatusPendingArchive {
			t.Fatalf("expected PENDING_ARCHIVE on rejected workload, got %s", s.Status)
		}
	}
}

func TestService_FleetUpgradeCleanAndConflictOffPath(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	v1, _ := h.svc.PublishTemplate(ctx, compliantTemplateInput())
	_, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(v1.ID, "checkout-api"))
	if err != nil {
		t.Fatalf("instantiate failed: %v", err)
	}
	v2In := compliantTemplateInput()
	v2In.SemVer = "v1.1.0"
	v2In.TemplateFiles[0].Content = "# {{.serviceName}} v2\nowner: {{.ownerGroup}}"
	v2, err := h.svc.PublishTemplate(ctx, v2In)
	if err != nil {
		t.Fatalf("publish v2 failed: %v", err)
	}
	prs, err := h.svc.TriggerFleetUpgrade(ctx, contracts.UpgradeBatchCommand{
		TenantID: "tenant-alpha", TargetTemplateID: v2.ID, Class: contracts.UpgradeClassSecurity, CVEID: "CVE-2026-0001",
	})
	if err != nil || len(prs) != 1 || prs[0].Status != contracts.UpgradeStatusPROpen {
		t.Fatalf("expected 1 clean PR_OPEN upgrade, got %+v err=%v", prs, err)
	}
	res1, err := h.svc.ResolveUpgradePR(ctx, service.ResolveUpgradeInput{
		TenantID: "tenant-alpha", UpgradeID: prs[0].ID, Event: string(machines.EventPassChecks),
		CIPassed: true, PolicyPassed: true, ExpectedVersion: prs[0].Version,
	})
	if err != nil {
		t.Fatalf("pass checks failed: %v", err)
	}
	merged, err := h.svc.ResolveUpgradePR(ctx, service.ResolveUpgradeInput{
		TenantID: "tenant-alpha", UpgradeID: prs[0].ID, Event: string(machines.EventMergeUpgradePR),
		CIPassed: true, PolicyPassed: true, ExpectedVersion: res1.Version,
	})
	if err != nil || merged.Status != contracts.UpgradeStatusMerged {
		t.Fatalf("expected MERGED, got %+v err=%v", merged, err)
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

func TestService_TemplateLifecycleAndConflictOffPathStreak(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	v1, err := h.svc.PublishTemplate(ctx, compliantTemplateInput())
	if err != nil {
		t.Fatalf("publish v1 failed: %v", err)
	}
	_, err = h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(v1.ID, "drift-svc"))
	if err != nil {
		t.Fatalf("instantiate failed: %v", err)
	}
	dep, err := h.svc.TransitionTemplateLifecycle(ctx, service.TransitionLifecycleInput{
		TenantID: "tenant-alpha", TemplateVersionID: v1.ID, Event: machines.EventDeprecateTemplate, ExpectedVersion: v1.Version,
	})
	if err != nil || dep.Status != contracts.TemplateStatusDeprecated {
		t.Fatalf("expected DEPRECATED, got %+v err=%v", dep, err)
	}
	yanked, err := h.svc.TransitionTemplateLifecycle(ctx, service.TransitionLifecycleInput{
		TenantID: "tenant-alpha", TemplateVersionID: v1.ID, Event: machines.EventYankTemplate, ExpectedVersion: dep.Version,
	})
	if err != nil || yanked.Status != contracts.TemplateStatusYanked {
		t.Fatalf("expected YANKED, got %+v err=%v", yanked, err)
	}
	if _, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(v1.ID, "after-yank")); err == nil {
		t.Fatal("expected yanked template to reject instantiation")
	}
	triggerConsecutiveConflictingUpgrades(t, h, ctx)
}

func triggerConsecutiveConflictingUpgrades(t *testing.T, h *testHarness, ctx context.Context) {
	t.Helper()
	repoURL := "https://git.internal/tenant-alpha/drift-svc.git"
	h.scm.mu.Lock()
	h.scm.trees[repoURL+"|main"] = []contracts.RenderedFile{
		{Path: "README.md", Content: "owner-customized"},
		{Path: "deploy/app.yaml", Content: "apiVersion: apps/v1\nkind: Rollout\nmetadata:\n  name: drift-svc\n"},
	}
	h.scm.mu.Unlock()
	for _, ver := range []string{"v1.1.0", "v1.2.0"} {
		vIn := compliantTemplateInput()
		vIn.SemVer = ver
		vIn.TemplateFiles[0].Content = "# {{.serviceName}} " + ver
		vt, err := h.svc.PublishTemplate(ctx, vIn)
		if err != nil {
			t.Fatalf("publish %s failed: %v", ver, err)
		}
		prs, err := h.svc.TriggerFleetUpgrade(ctx, contracts.UpgradeBatchCommand{TenantID: "tenant-alpha", TargetTemplateID: vt.ID, Class: contracts.UpgradeClassRoutine})
		if err != nil || len(prs) != 1 || !prs[0].HasConflicts || prs[0].Status != contracts.UpgradeStatusNeedsManualResolution {
			t.Fatalf("expected conflict upgrade PR for %s, got %+v err=%v", ver, prs, err)
		}
	}
	lin, err := h.svc.GetLineageByService(ctx, "tenant-alpha", "drift-svc")
	if err != nil || !lin.OffPath || lin.ConflictStreak != 2 {
		t.Fatalf("expected OffPath=true and ConflictStreak=2 after 2 conflicts, got %+v err=%v", lin, err)
	}
}
