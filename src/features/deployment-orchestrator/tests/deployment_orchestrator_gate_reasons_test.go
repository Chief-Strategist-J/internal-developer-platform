/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR GATE REASONS TESTS (V.3 role 04)

 1. Role:
    - Verifies a blocked image gate keeps every finding on the failed stage, most severe first, each with a fix, and that the list survives the Postgres round trip.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
)

type findingsGate struct{ assessment contracts.GateAssessment }

func (g findingsGate) Assess(context.Context, string, string, contracts.BuiltImage) (contracts.GateAssessment, error) {
	return g.assessment, nil
}

func gateStage(run contracts.DeploymentRun) contracts.StageResult {
	for _, st := range run.Stages {
		if st.Stage == contracts.StageImageGate {
			return st
		}
	}
	return contracts.StageResult{}
}

func TestDOBlockedImageGateKeepsEveryFindingSortedWithFixesDO_BUILD_IMAGE_GATE(t *testing.T) {
	builder, rollout := &fakeBuilder{}, &pbRollout{}
	svc, env := pbService(t, builder, rollout)
	gate := findingsGate{assessment: contracts.GateAssessment{
		Status: "BLOCKED", BlockReason: "critical CVE budget exceeded",
		Findings: []contracts.GateFinding{
			{ID: "CVE-2026-0002", Package: "libssl", InstalledVersion: "1.0", Severity: "LOW"},
			{ID: "CVE-2026-0001", Package: "zlib", InstalledVersion: "1.2", FixedVersion: "1.3", Severity: "CRITICAL", HasFix: true},
			{ID: "CVE-2026-0003", Package: "curl", InstalledVersion: "8.0", Severity: "HIGH"},
		},
	}}
	svc.WithBuild(builder, nil, nil, gate, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	run, _ := svc.StartDeployment(context.Background(), pbRequest(env.tenant("a"), contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	got, _ := env.repo.GetRunByID(context.Background(), env.tenant("a"), run.ID)
	reasons := gateStage(*got).Reasons
	if len(reasons) != 4 {
		t.Fatalf("want the policy refusal and all 3 findings, got %+v", reasons)
	}
	if reasons[0].Severity != contracts.ReasonSeverityCritical || reasons[0].Code != "CVE-2026-0001" || reasons[3].Severity != contracts.ReasonSeverityLow {
		t.Fatalf("reasons must be most severe first, got %+v", reasons)
	}
	for _, r := range reasons {
		if r.Title == "" || r.Fix == "" {
			t.Fatalf("every reason needs a title and a fix: %+v", r)
		}
	}
	if len(rollout.digests) != 0 {
		t.Fatal("a blocked image must not roll out")
	}
}

func TestDOGateFailureReasonsAreBoundedDO_BUILD_IMAGE_GATE(t *testing.T) {
	findings := make([]contracts.GateFinding, 0, contracts.MaxStageReasons+25)
	for i := 0; i < contracts.MaxStageReasons+25; i++ {
		findings = append(findings, contracts.GateFinding{ID: "CVE-X", Package: "p", InstalledVersion: "1", Severity: "bogus"})
	}
	reasons := contracts.GateFailureReasons(contracts.GateAssessment{Findings: findings})
	if len(reasons) != contracts.MaxStageReasons || reasons[0].Severity != contracts.ReasonSeverityUnknown {
		t.Fatalf("len=%d first=%+v", len(reasons), reasons[0])
	}
}
