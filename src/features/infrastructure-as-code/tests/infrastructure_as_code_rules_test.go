/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE RULES TESTS (V.3 role 14, tier rules)

1. Purpose:
   - One test per decision branch of the request, cost, approval, plan policy, state, drift and generation rules.
2. Invariants:
   - Zero inline comments below this header.
*/

package tests

import (
	"errors"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func mustModule(t *testing.T, name string) contracts.Module {
	t.Helper()
	m, err := rules.FindModule(testPolicy(), name, modVer)
	if err != nil {
		t.Fatalf("module %s: %v", name, err)
	}
	return m
}

func ruleID(err error) string {
	var app *sharederrors.ApplicationError
	if errors.As(err, &app) {
		return app.RuleID
	}
	return ""
}

func TestRules_Catalog_EnvClass_CloudAllowed(t *testing.T) {
	p := testPolicy()
	if _, err := rules.FindModule(p, "retired", modVer); err == nil {
		t.Fatal("deprecated module must be rejected")
	}
	if _, err := rules.FindModule(p, modDB, "9.9.9"); err == nil {
		t.Fatal("unknown version must be rejected")
	}
	if _, err := rules.ResolveEnvClass(p, "unknown-env"); err == nil {
		t.Fatal("unknown env must be rejected")
	}
	if c, err := rules.ResolveEnvClass(p, envProd); err != nil || c != "prod" {
		t.Fatalf("prod class: %q %v", c, err)
	}
	if err := rules.CloudAllowed(p, mustModule(t, modDB), "aws"); err == nil {
		t.Fatal("aws without named regions must be refused (Q-C02)")
	}
	if err := rules.CloudAllowed(p, mustModule(t, modQueue), "aws"); err == nil {
		t.Fatal("module without aws implementation must be refused")
	}
	if err := rules.CloudAllowed(p, mustModule(t, modDB), cloudGCP); err != nil {
		t.Fatalf("gcp allowed: %v", err)
	}
}

func TestRules_ValidateInputs_Branches(t *testing.T) {
	m := mustModule(t, modDB)
	cases := map[string]map[string]any{
		"unknown key":   {"size_class": "small", "raw_resource": "x"},
		"missing":       {},
		"bad enum":      {"size_class": "huge"},
		"bad bool":      {"size_class": "small", "ha": "yes"},
		"bad int":       {"size_class": "small", "replicas": 1.5},
		"bad string":    {"size_class": 7},
		"bad bool type": {"size_class": "small", "ha": 1},
	}
	for name, in := range cases {
		if err := rules.ValidateInputs(m, in); err == nil || ruleID(err) != rules.RuleInputs {
			t.Errorf("%s: expected IAC-06 rejection, got %v", name, err)
		}
	}
	if err := rules.ValidateInputs(m, map[string]any{"size_class": "small", "ha": true, "replicas": 2.0}); err != nil {
		t.Fatalf("valid inputs rejected: %v", err)
	}
}

func TestRules_UpgradeJustification_And_CrossCloud(t *testing.T) {
	m := mustModule(t, modDB)
	var rejected *sharederrors.ApplicationError
	if err := rules.CheckUpgradeJustified(m, cloudGCP, map[string]any{"size_class": "medium"}); !errors.As(err, &rejected) || len(rejected.Fields) != 1 || rejected.Fields[0].Pointer != "/inputs/justification" {
		t.Fatalf("upgrade without justification must be rejected at /inputs/justification, got %v", err)
	}
	if err := rules.CheckUpgradeJustified(m, cloudGCP, map[string]any{"size_class": "medium", "justification": "load test"}); err != nil {
		t.Fatalf("justified upgrade: %v", err)
	}
	if err := rules.CheckUpgradeJustified(m, cloudGCP, map[string]any{"size_class": "small"}); err != nil {
		t.Fatalf("smallest class needs no justification: %v", err)
	}
	p := testPolicy()
	if cross, err := rules.CheckCrossCloud(p, cloudGCP, map[string]any{}); cross || err != nil {
		t.Fatalf("no peer: %v %v", cross, err)
	}
	if cross, err := rules.CheckCrossCloud(p, cloudGCP, map[string]any{"peer_cloud": cloudGCP}); cross || err != nil {
		t.Fatalf("same cloud peer: %v %v", cross, err)
	}
	if _, err := rules.CheckCrossCloud(p, cloudGCP, map[string]any{"peer_cloud": "aws", "flow_id": "nope"}); ruleID(err) != rules.RuleFlow {
		t.Fatalf("unregistered flow must be rejected, got %v", err)
	}
	if cross, err := rules.CheckCrossCloud(p, cloudGCP, map[string]any{"peer_cloud": "aws", "flow_id": "flow-registered"}); !cross || err != nil {
		t.Fatalf("registered flow: %v %v", cross, err)
	}
}

func TestRules_CostGate_Branches(t *testing.T) {
	p := testPolicy()
	m := mustModule(t, modQueue)
	in := rules.CostInput{Module: m, Cloud: cloudGCP, EnvClass: "nonprod", Inputs: map[string]any{"size_class": "medium"}, Budget: 1000, Threshold: 100, Current: 950, NewMonthly: 20}
	res := rules.CostGate(p, in, false)
	if res.MonthlyDelta != 20 || res.Projected != 970 || res.OverBudget || res.OverThreshold || res.Headroom != 50 {
		t.Fatalf("within limits: %+v", res)
	}
	if len(res.Suggestions) != 2 {
		t.Fatalf("expected smaller class and spot suggestions, got %v", res.Suggestions)
	}
	in.NewMonthly, in.OldMonthly = 150, 20
	res = rules.CostGate(p, in, false)
	if !res.OverBudget || !res.OverThreshold || res.MonthlyDelta != 130 {
		t.Fatalf("over limits: %+v", res)
	}
	in.EgressGB, in.NewMonthly, in.OldMonthly, in.EnvClass = 100, 0, 0, "prod"
	res = rules.CostGate(p, in, true)
	if !res.EgressFlagged || res.EgressMonthly != 9 {
		t.Fatalf("egress: %+v", res)
	}
}

func TestRules_BudgetExhausted_Retention_Savings_Expiry_Identity(t *testing.T) {
	p := testPolicy()
	if err := rules.BudgetExhausted(p, contracts.OpCreate, 100, 100); ruleID(err) != rules.RuleCostGate {
		t.Fatalf("exhausted create must be blocked, got %v", err)
	}
	if err := rules.BudgetExhausted(p, contracts.OpDestroy, 100, 100); err != nil {
		t.Fatalf("destroy is never blocked: %v", err)
	}
	if err := rules.BudgetExhausted(p, contracts.OpCreate, 100, 99); err != nil {
		t.Fatalf("headroom left: %v", err)
	}
	p.BlockExhausted = false
	if err := rules.BudgetExhausted(p, contracts.OpCreate, 100, 100); err != nil {
		t.Fatalf("report-only mode: %v", err)
	}
	db := mustModule(t, modDB)
	if err := rules.ValidateRetention(db, contracts.OpDestroy, ""); ruleID(err) != rules.RuleRetention {
		t.Fatalf("data destroy needs retention: %v", err)
	}
	if err := rules.ValidateRetention(db, contracts.OpDestroy, contracts.RetainSnapshot); err != nil {
		t.Fatalf("retention given: %v", err)
	}
	if err := rules.ValidateRetention(mustModule(t, modNet), contracts.OpDestroy, ""); err != nil {
		t.Fatalf("non-data destroy: %v", err)
	}
	if err := rules.CheckSavingsChange(p, map[string]any{"ha": false}); ruleID(err) != rules.RuleSavings {
		t.Fatalf("protected input must be rejected: %v", err)
	}
	if err := rules.CheckSavingsChange(p, map[string]any{"schedule": "office-hours"}); err != nil {
		t.Fatalf("schedule saving: %v", err)
	}
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if exp := rules.ExpiryFor(p, "dev", now); exp == nil || !exp.Equal(now.Add(168*time.Hour)) {
		t.Fatalf("dev TTL: %v", exp)
	}
	if rules.ExpiryFor(p, "prod", now) != nil {
		t.Fatal("prod has no TTL")
	}
	run := contracts.Run{PublicID: "iacrun_1", TenantID: tenantA, Env: "dev", EnvClass: "nonprod", Cloud: cloudGCP, StackKind: "data"}
	id := rules.ResolveIdentity(p, run)
	if id.Role != "tf-data-nonprod" || id.ServiceAccount != "sa-tf-gcp-data-nonprod" || id.SessionName != "iacrun_1" || id.SessionSeconds != 3600 || id.Tags["tenant"] != tenantA {
		t.Fatalf("identity: %+v", id)
	}
	if rules.StackKey("gcp", "t", "dev", "data") != "gcp/t/dev/data" {
		t.Fatal("stack key")
	}
	if err := rules.CheckStackFree(&contracts.Stack{Key: "k", Status: contracts.StackFrozen}); err == nil {
		t.Fatal("frozen stack must refuse new runs")
	}
	if err := rules.CheckStackFree(nil); err != nil {
		t.Fatalf("no stack yet: %v", err)
	}
}

func TestRules_ClassifyChange_And_RequiredRoles(t *testing.T) {
	p := testPolicy()
	none, costly := contracts.CostResult{}, contracts.CostResult{OverBudget: true}
	cases := []struct {
		pol   contracts.PolicyResult
		cost  contracts.CostResult
		class string
		roles []string
	}{
		{contracts.PolicyResult{}, none, contracts.ClassNormal, []string{"TenantOwner"}},
		{contracts.PolicyResult{}, costly, contracts.ClassCost, []string{"BudgetApprover"}},
		{contracts.PolicyResult{}, contracts.CostResult{OverThreshold: true}, contracts.ClassCost, []string{"BudgetApprover"}},
		{contracts.PolicyResult{IAMChange: true}, none, contracts.ClassIAM, []string{"SecurityApprover"}},
		{contracts.PolicyResult{DataDestructive: true}, none, contracts.ClassDataDestructive, []string{"DataOwner", "SecurityApprover"}},
		{contracts.PolicyResult{DataDestructive: true, IAMChange: true}, costly, contracts.ClassDataDestructive, []string{"DataOwner", "SecurityApprover", "BudgetApprover"}},
	}
	for i, c := range cases {
		if got := rules.ClassifyChange(c.pol, c.cost); got != c.class {
			t.Errorf("case %d class %s want %s", i, got, c.class)
		}
		if got := rules.RequiredRoles(p, c.pol, c.cost); strings.Join(got, ",") != strings.Join(c.roles, ",") {
			t.Errorf("case %d roles %v want %v", i, got, c.roles)
		}
	}
	p.DataApprovers = 3
	if got := rules.RequiredRoles(p, contracts.PolicyResult{DataDestructive: true}, none); len(got) != 3 {
		t.Fatalf("configured minimum approvers: %v", got)
	}
}

func approvalRun(class string, roles ...string) contracts.Run {
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	return contracts.Run{PublicID: "iacrun_1", TenantID: tenantA, RequesterID: "alice", Status: contracts.StatusAwaitingApproval, PlanHash: "h1", PlannedAt: now, UpdatedAt: now, CreatedAt: now, ChangeClass: class, RequiredApprovals: roles}
}

func TestRules_ApplyApproval_Branches(t *testing.T) {
	p, now := testPolicy(), time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)
	normal := approvalRun(contracts.ClassNormal, "TenantOwner")
	if _, err := rules.ApplyApproval(p, normal, principal("", tenantA, "TenantOwner"), "h1", now); err == nil {
		t.Fatal("empty approver id must be refused")
	}
	if _, err := rules.ApplyApproval(p, normal, mallory, "h1", now); err == nil {
		t.Fatal("foreign tenant approver must be refused")
	}
	stale := normal
	stale.Status = contracts.StatusPlanning
	if _, err := rules.ApplyApproval(p, stale, alice, "h1", now); err == nil {
		t.Fatal("wrong status must be refused")
	}
	if _, err := rules.ApplyApproval(p, normal, alice, "h1", now.Add(5*time.Hour)); err == nil {
		t.Fatal("stale plan must be refused")
	}
	if _, err := rules.ApplyApproval(p, normal, alice, "other", now); err == nil {
		t.Fatal("hash mismatch must be refused")
	}
	if _, err := rules.ApplyApproval(p, normal, principal("zed", tenantA, "Viewer"), "h1", now); err == nil {
		t.Fatal("principal without a still-required role must be refused")
	}
	done, err := rules.ApplyApproval(p, normal, alice, "h1", now)
	if err != nil || !rules.ApprovalsSatisfied(done) {
		t.Fatalf("normal self approval: %v", err)
	}
	if _, err = rules.ApplyApproval(p, done, alice, "h1", now); err == nil {
		t.Fatal("no open role remains after satisfied")
	}
}

func TestRules_ApplyApproval_RequesterSeparation_And_DistinctApprovers(t *testing.T) {
	p, now := testPolicy(), time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)
	cost := approvalRun(contracts.ClassCost, "BudgetApprover")
	cost.RequesterID = "bob"
	if _, err := rules.ApplyApproval(p, cost, bob, "h1", now); ruleID(err) != rules.RuleApproval {
		t.Fatalf("requester must not approve cost class: %v", err)
	}
	p.NormalSelf = false
	normal := approvalRun(contracts.ClassNormal, "TenantOwner")
	if _, err := rules.ApplyApproval(p, normal, alice, "h1", now); ruleID(err) != rules.RuleApproval {
		t.Fatalf("self approval disabled by config: %v", err)
	}
	data := approvalRun(contracts.ClassDataDestructive, "DataOwner", "SecurityApprover")
	step, err := rules.ApplyApproval(testPolicy(), data, dana, "h1", now)
	if err != nil || rules.ApprovalsSatisfied(step) {
		t.Fatalf("first data approver: %v", err)
	}
	both := principal("dana", tenantA, "DataOwner", "SecurityApprover")
	if _, err = rules.ApplyApproval(testPolicy(), step, both, "h1", now); err == nil {
		t.Fatal("the same person may not approve twice")
	}
	step, err = rules.ApplyApproval(testPolicy(), step, sam, "h1", now)
	if err != nil || !rules.ApprovalsSatisfied(step) {
		t.Fatalf("second distinct approver: %v", err)
	}
	if rules.ApprovalsSatisfied(contracts.Run{}) {
		t.Fatal("empty requirements are never satisfied")
	}
}

func TestRules_PlanFresh_ApprovalExpired_HasRole(t *testing.T) {
	p, now := testPolicy(), time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	run := approvalRun(contracts.ClassNormal, "TenantOwner")
	if !rules.PlanFresh(p, run, now.Add(time.Hour)) || rules.PlanFresh(p, run, now.Add(5*time.Hour)) || rules.PlanFresh(p, contracts.Run{}, now) {
		t.Fatal("plan freshness")
	}
	if rules.ApprovalExpired(p, run, now.Add(time.Hour)) || !rules.ApprovalExpired(p, run, now.Add(25*time.Hour)) {
		t.Fatal("approval expiry")
	}
	if !rules.HasRole(alice, "TenantOwner") || rules.HasRole(alice, "") || rules.HasRole(alice, "DataOwner") {
		t.Fatal("role check")
	}
}

func TestStackEngineIsPinnedPerKindOrDefaulted(t *testing.T) {
	p := testPolicy()
	if got, err := rules.EngineFor(p, "data"); err != nil || got != contracts.EngineOpenTofu {
		t.Fatalf("default engine = %q, %v", got, err)
	}
	p.Catalog[0].Engine = contracts.EngineTerraform
	if got, err := rules.EngineFor(p, "data"); err != nil || got != contracts.EngineTerraform {
		t.Fatalf("pinned engine = %q, %v", got, err)
	}
	if id := rules.ResolveIdentity(p, contracts.Run{StackKind: "data"}); id.Engine != contracts.EngineTerraform {
		t.Fatalf("runner identity engine = %q", id.Engine)
	}
	p.Catalog = append(p.Catalog, contracts.Module{Name: "second-db", StackKind: "data", Engine: contracts.EngineOpenTofu})
	if _, err := rules.EngineFor(p, "data"); !rules.ScanFailure(err) {
		t.Fatalf("two engines on one state file must be rejected, got %v", err)
	}
	p.Engine = "pulumi"
	if _, err := rules.EngineFor(p, "network"); !rules.ScanFailure(err) {
		t.Fatalf("unknown engine must be rejected, got %v", err)
	}
}

func TestStateBackendUsesEachCloudsOwnArguments(t *testing.T) {
	cases := map[string]struct{ want, absent []string }{
		"gcp": {want: []string{`"gcs"`, `"prefix"`, `"kms_encryption_key":"cmek"`}, absent: []string{"use_lockfile", "dynamodb_table"}},
		"aws": {want: []string{`"s3"`, `"key":"tenants/stack/terraform.tfstate"`, `"encrypt":true`, `"kms_key_id":"kms"`, `"use_lockfile":true`}, absent: []string{"prefix", "dynamodb_table"}},
	}
	for cloud, c := range cases {
		run := contracts.Run{PublicID: "run_1", TenantID: "t1", Env: "dev", Cloud: cloud, Module: modDB, StackKind: "data", StackKey: "stack", RequesterID: "u1"}
		raw, err := rules.RenderStackConfig(testPolicy(), run, mustModule(t, modDB))
		if err != nil {
			t.Fatalf("%s: %v", cloud, err)
		}
		for _, s := range c.want {
			if !strings.Contains(raw, s) {
				t.Errorf("%s backend missing %s in %s", cloud, s, raw)
			}
		}
		for _, s := range c.absent {
			if strings.Contains(raw, s) {
				t.Errorf("%s backend must not contain %s: %s", cloud, s, raw)
			}
		}
		if err := rules.ScanConfig(testPolicy(), run, raw); err != nil {
			t.Errorf("%s generated config fails its own scan: %v", cloud, err)
		}
	}
}
