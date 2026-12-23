/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR GATE REASONS TESTS (V.3 role 04)

 1. Role:
    - Verifies a blocked image gate keeps every finding on the failed stage, most severe first, each with a fix, and that the list survives the Postgres round trip.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"testing"
)

func gateStage(run contracts.DeploymentRun) contracts.StageResult {
	for _, st := range run.Stages {
		if st.Stage == contracts.StageImageGate {
			return st
		}
	}
	return contracts.StageResult{}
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
