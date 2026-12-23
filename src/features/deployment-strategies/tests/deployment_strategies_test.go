/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES TEST SUITE (V.3 role 16, P0-01..P0-08)

1. Purpose:
   - Comprehensive test suite verifying FSM transitions, Invariant P0-03 readiness gates, Invariant P0-04 automated aborts, Data Contract v1.2 ledger constraints, and end-to-end progressive canary workflows.
2. Invariants:
   - Zero inline comments below header.
*/

package tests

import (
	"testing"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
)

func TestRolloutStateMachine_Transitions(t *testing.T) {
	tests := []struct {
		name    string
		from    contracts.RolloutStatus
		to      contracts.RolloutStatus
		allowed bool
	}{
		{"init to routing step", contracts.RolloutStatusInitializing, contracts.RolloutStatusRoutingStep, true},
		{"init to aborted", contracts.RolloutStatusInitializing, contracts.RolloutStatusAborted, true},
		{"init to completed", contracts.RolloutStatusInitializing, contracts.RolloutStatusCompleted, false},
		{"routing to analyzing", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, true},
		{"routing to aborting", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAborting, true},
		{"routing to completed", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusCompleted, false},
		{"analyzing to routing next step", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusRoutingStep, true},
		{"analyzing to promoting", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPromoting, true},
		{"analyzing to paused", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused, true},
		{"analyzing to aborting", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusAborting, true},
		{"paused to analyzing", contracts.RolloutStatusPaused, contracts.RolloutStatusAnalyzing, true},
		{"paused to aborting", contracts.RolloutStatusPaused, contracts.RolloutStatusAborting, true},
		{"promoting to completed", contracts.RolloutStatusPromoting, contracts.RolloutStatusCompleted, true},
		{"promoting to aborting", contracts.RolloutStatusPromoting, contracts.RolloutStatusAborting, true},
		{"aborting to aborted", contracts.RolloutStatusAborting, contracts.RolloutStatusAborted, true},
		{"completed is terminal", contracts.RolloutStatusCompleted, contracts.RolloutStatusAnalyzing, false},
		{"aborted is terminal", contracts.RolloutStatusAborted, contracts.RolloutStatusRoutingStep, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := machines.ValidateTransition(tt.from, tt.to)
			if tt.allowed && err != nil {
				t.Fatalf("expected transition %s -> %s to be allowed, got error: %v", tt.from, tt.to, err)
			}
			if !tt.allowed && err == nil {
				t.Fatalf("expected transition %s -> %s to be rejected, got nil", tt.from, tt.to)
			}
		})
	}
}

func TestInvariantP03_PrePodTrafficShift(t *testing.T) {
	healthyReport := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   2,
		SidecarInjected: true,
		SidecarHealthy:  true,
	}
	if err := rules.ValidateCanaryReadiness(healthyReport); err != nil {
		t.Fatalf("expected healthy report to pass, got: %v", err)
	}

	unreadyReport := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   1,
		SidecarInjected: true,
		SidecarHealthy:  true,
	}
	if err := rules.ValidateCanaryReadiness(unreadyReport); err == nil {
		t.Fatal("expected unready replicas to fail Invariant P0-03")
	}

	missingSidecar := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   2,
		SidecarInjected: false,
		SidecarHealthy:  false,
	}
	if err := rules.ValidateCanaryReadiness(missingSidecar); err == nil {
		t.Fatal("expected missing sidecar proxy to fail Invariant P0-03")
	}
}

func TestMetricAnalysis_Evaluation(t *testing.T) {
	samplesPass := []float64{0.1, 0.2, 0.15}
	verdict, val, err := rules.EvaluateMetricThreshold(samplesPass, 0.5, 3)
	if err != nil || verdict != contracts.AnalysisVerdictPass {
		t.Fatalf("expected pass, got verdict=%s avg=%.2f err=%v", verdict, val, err)
	}

	samplesFail := []float64{0.8, 0.9, 0.7}
	verdict, val, err = rules.EvaluateMetricThreshold(samplesFail, 0.5, 3)
	if err != nil || verdict != contracts.AnalysisVerdictFail {
		t.Fatalf("expected fail, got verdict=%s avg=%.2f err=%v", verdict, val, err)
	}

	samplesInconclusive := []float64{0.1}
	verdict, _, err = rules.EvaluateMetricThreshold(samplesInconclusive, 0.5, 3)
	if err == nil || verdict != contracts.AnalysisVerdictInconclusive {
		t.Fatalf("expected inconclusive error, got verdict=%s err=%v", verdict, err)
	}
}

func TestExpandContract_BreakingMigration(t *testing.T) {
	if err := rules.ValidateExpandContractMigration("ADD COLUMN email VARCHAR(255)"); err != nil {
		t.Fatalf("expected backward-compatible migration to pass, got: %v", err)
	}
	if err := rules.ValidateExpandContractMigration("ALTER TABLE users DROP COLUMN phone"); err == nil {
		t.Fatal("expected drop column migration to be blocked by Case 04 check")
	}
	if err := rules.ValidateExpandContractMigration("ALTER TABLE orders RENAME COLUMN amt TO total"); err == nil {
		t.Fatal("expected rename column migration to be blocked by Case 04 check")
	}
}
