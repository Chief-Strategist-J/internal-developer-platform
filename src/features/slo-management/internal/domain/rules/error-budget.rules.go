/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ERROR BUDGET & LOW-VOLUME GUARD RULES (TIER 1, CASE 01)

 1. Role:
    - Computes fixed-point integer SLI (ppm), allowable errors, and remaining error budget (ppm)
      without float equality or overflow using math/big integer ratios.
    - Enforces Case 01 low-volume guard: TotalRequests < MinTrafficFloor defers budget depletion
      unless ConsumedErrors >= MinAbsoluteErrorCount.
 2. Invariants:
    - Pure domain logic: zero I/O, zero time.Now(), <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package rules

import (
	"math/big"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type BudgetCalculation struct {
	AllowableErrors    int64
	SLIPpm             int64
	RemainingBudgetPpm int64
	LowVolumeDeferred  bool
	BudgetState        contracts.BudgetState
}

func CalculateErrorBudget(
	slo contracts.SLODefinition,
	sample contracts.SLIMetricSample,
	cfg contracts.SLOPolicyConfig,
) (BudgetCalculation, error) {
	if err := cfg.Validate(); err != nil {
		return BudgetCalculation{}, err
	}
	if sample.TotalRequests < 0 || sample.ConsumedErrors < 0 {
		return BudgetCalculation{}, contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-CALC-01", "metric counts must be non-negative")
	}
	minTraffic := maxInt64(slo.MinTrafficFloor, cfg.MinTrafficFloor)
	minErrors := maxInt64(slo.MinAbsoluteErrorCount, cfg.MinAbsoluteErrorCount)
	lowVol := sample.TotalRequests < minTraffic
	if sample.TotalRequests == 0 {
		return buildZeroTrafficResult(sample.ConsumedErrors, minErrors, cfg), nil
	}
	return computeNonZeroBudget(slo, sample, cfg, lowVol, minErrors), nil
}

func buildZeroTrafficResult(consumed int64, minErrors int64, cfg contracts.SLOPolicyConfig) BudgetCalculation {
	if consumed >= minErrors {
		return BudgetCalculation{
			AllowableErrors: 0, SLIPpm: 0, RemainingBudgetPpm: *cfg.FreezeThresholdPpm,
			LowVolumeDeferred: false, BudgetState: contracts.BudgetStateErrorBudgetDepleted,
		}
	}
	return BudgetCalculation{
		AllowableErrors: 0, SLIPpm: contracts.PpmScale, RemainingBudgetPpm: contracts.PpmScale,
		LowVolumeDeferred: true, BudgetState: contracts.BudgetStateDeferredLowTraffic,
	}
}

func computeNonZeroBudget(
	slo contracts.SLODefinition,
	sample contracts.SLIMetricSample,
	cfg contracts.SLOPolicyConfig,
	lowVol bool,
	minErrors int64,
) BudgetCalculation {
	allowableRatePpm := contracts.PpmScale - slo.TargetPpm
	allowableErrors := scaledRatio(sample.TotalRequests, allowableRatePpm, contracts.PpmScale)
	errRatioPpm := clampPpm(scaledRatio(sample.ConsumedErrors, contracts.PpmScale, sample.TotalRequests))
	sliPpm := contracts.PpmScale - errRatioPpm
	remainingPpm := computeRemainingBudgetPpm(sample.ConsumedErrors, sample.TotalRequests, allowableRatePpm)
	state := classifyBudgetState(remainingPpm, *cfg.FreezeThresholdPpm, lowVol, sample.ConsumedErrors, minErrors)
	return BudgetCalculation{
		AllowableErrors: allowableErrors, SLIPpm: sliPpm, RemainingBudgetPpm: remainingPpm,
		LowVolumeDeferred: lowVol && sample.ConsumedErrors < minErrors, BudgetState: state,
	}
}

func classifyBudgetState(remainingPpm int64, freezeThreshold int64, lowVol bool, consumed int64, minErrors int64) contracts.BudgetState {
	if lowVol && consumed < minErrors {
		return contracts.BudgetStateDeferredLowTraffic
	}
	if remainingPpm <= freezeThreshold {
		return contracts.BudgetStateErrorBudgetDepleted
	}
	return contracts.BudgetStateCalculated
}

func computeRemainingBudgetPpm(consumed int64, total int64, allowableRatePpm int64) int64 {
	num := new(big.Int).Mul(big.NewInt(consumed), big.NewInt(contracts.PpmScale))
	num.Mul(num, big.NewInt(contracts.PpmScale))
	den := new(big.Int).Mul(big.NewInt(total), big.NewInt(allowableRatePpm))
	consumedBudgetPpm := new(big.Int).Div(num, den)
	return contracts.PpmScale - consumedBudgetPpm.Int64()
}

func scaledRatio(a int64, b int64, den int64) int64 {
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	return new(big.Int).Div(num, big.NewInt(den)).Int64()
}

func clampPpm(v int64) int64 {
	if v < 0 {
		return 0
	}
	if v > contracts.PpmScale {
		return contracts.PpmScale
	}
	return v
}

func maxInt64(a int64, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
