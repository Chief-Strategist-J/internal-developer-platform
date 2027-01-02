package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
)

func TestStepHold(t *testing.T) {
	exec := contracts.RolloutExecution{Status: contracts.RolloutStatusAnalyzing}
	plan := contracts.RolloutPlan{Steps: []contracts.CanaryStep{{}}}
	require.True(t, rules.RolloutProgressing(exec))
	require.Equal(t, contracts.AnalysisWindow, rules.StepHold(exec, plan))
	plan.Steps[0].PauseDuration = time.Second
	require.Equal(t, time.Second, rules.StepHold(exec, plan))
	exec.Status = contracts.RolloutStatusRoutingStep
	require.Zero(t, rules.StepHold(exec, plan))
}
