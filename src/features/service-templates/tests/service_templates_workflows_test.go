/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES WORKFLOW & ADAPTER TESTS

 1. Role:
    - Tests pure instantiation and upgrade workflows, sandboxed Go text/template rendering
      (missingkey=error, YAML validation, path containment), and 3-way merge conflict preservation.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/domain/workflows"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
)

func TestWorkflow_PrepareInstantiationAndUUIDv5(t *testing.T) {
	cfg := testPolicyConfig()
	tpl := compliantTemplateInput()
	tpl.Status = contracts.TemplateStatusActive
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	cmd := contracts.InstantiateCommand{
		TenantID: "tenant-alpha", ServiceName: "billing-svc", Namespace: "billing-prod",
		OwnerGroup: "payments-team", CallerGroups: []string{"payments-team"},
		CostCenter: "cc-101", Environment: "prod",
		ImageRef: "registry.internal/billing@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Answers:  []contracts.TemplateAnswer{{Key: "serviceName", Value: "billing-svc"}, {Key: "ownerGroup", Value: "payments-team"}},
	}
	plan, err := workflows.PrepareInstantiationPlan(tpl, cmd, cfg, now)
	if err != nil {
		t.Fatalf("prepare instantiation failed: %v", err)
	}
	if plan.IdempotencyKey != workflows.DeriveDeterministicIdempotencyKey("tenant-alpha", "billing-svc") {
		t.Fatalf("idempotency key not deterministic: %s", plan.IdempotencyKey)
	}
	if plan.WorkloadSpec.Namespace != "billing-prod" || !strings.HasPrefix(plan.LineageManifest.ParametersDigest, "sha256:") {
		t.Fatalf("unexpected workload spec or digest: %+v", plan)
	}
}

func TestAdapter_SandboxRendererStrictUndefinedAndYAML(t *testing.T) {
	renderer := adapters.NewSandboxTemplateRendererAdapter()
	ctx := context.Background()
	cfg := testPolicyConfig()
	_, err := renderer.Render(ctx, ports.RenderInput{
		TemplateID: "tpl-go", PolicyConfig: cfg,
		TemplateFiles: []contracts.RenderedFile{{Path: "deploy/app.yaml", Content: "name: {{.missingKey}}"}},
		Answers:       []contracts.TemplateAnswer{{Key: "serviceName", Value: "orders"}},
	})
	if err == nil {
		t.Fatal("expected strict missingkey=error failure")
	}
	out, err := renderer.Render(ctx, ports.RenderInput{
		TemplateID: "tpl-go", PolicyConfig: cfg,
		TemplateFiles: []contracts.RenderedFile{{Path: "deploy/app.yaml", Content: "name: {{.serviceName}}"}},
		Answers:       []contracts.TemplateAnswer{{Key: "serviceName", Value: "orders"}},
	})
	if err != nil || len(out.Files) != 1 || out.Files[0].Content != "name: orders" {
		t.Fatalf("unexpected render output: %+v err=%v", out, err)
	}
}

func TestAdapter_ThreeWayMergeCleanAndConflict(t *testing.T) {
	m := adapters.NewGitMerge3Adapter()
	ctx := context.Background()
	res, err := m.ThreeWayMerge(ctx, ports.Merge3Input{
		Ancestor: []contracts.RenderedFile{{Path: "main.go", Content: "line1\nline2"}, {Path: "Dockerfile", Content: "FROM base:v1"}},
		Ours:     []contracts.RenderedFile{{Path: "main.go", Content: "line1\ncustom-logic"}, {Path: "Dockerfile", Content: "FROM base:v1"}},
		Theirs:   []contracts.RenderedFile{{Path: "main.go", Content: "line1\nline2"}, {Path: "Dockerfile", Content: "FROM base:v2"}},
	})
	if err != nil || res.HasConflicts {
		t.Fatalf("expected clean 3-way merge preserving owner customization, got %+v err=%v", res, err)
	}
	if res.MergedFiles[0].Content != "FROM base:v2" || res.MergedFiles[1].Content != "line1\ncustom-logic" {
		t.Fatalf("unexpected merged files: %+v", res.MergedFiles)
	}
	confRes, err := m.ThreeWayMerge(ctx, ports.Merge3Input{
		Ancestor: []contracts.RenderedFile{{Path: "main.go", Content: "v1"}},
		Ours:     []contracts.RenderedFile{{Path: "main.go", Content: "owner-edit"}},
		Theirs:   []contracts.RenderedFile{{Path: "main.go", Content: "template-v2"}},
	})
	if err != nil || !confRes.HasConflicts || !strings.Contains(confRes.MergedFiles[0].Content, "<<<<<<< HEAD") {
		t.Fatalf("expected explicit conflict markers, got %+v err=%v", confRes, err)
	}
}
