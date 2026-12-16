/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MULTI-WINDOW MULTI-BURN-RATE ALERT RULES (TIER 2, P0-01, CASE 01)

 1. Role:
    - Evaluates Google SRE Multi-Window Multi-Burn-Rate pairs using fixed-point milli-burn rates:
      * Critical (14.4x): Long1h >= Critical.BurnRateMilli && Short5m >= Critical.BurnRateMilli -> PagerDuty (5m SLA)
      * Severe (6x): Long6h >= Severe.BurnRateMilli && Short30m >= Severe.BurnRateMilli -> PagerDuty (15m SLA)
      * Slow (1x): SlowLong >= Slow.BurnRateMilli && SlowShort >= Slow.BurnRateMilli -> Jira sprint ticket
    - Suppresses burn-rate paging when LowVolumeDeferred is true (Case 01).
 2. Invariants:
    - Pure domain rules: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package rules

import "internal-developer-platform/src/features/slo-management/internal/contracts"

type BurnDecision struct {
	Classification contracts.BurnClassification
	ShouldDispatch bool
	Channel        contracts.AlertChannel
	BurnRateMilli  int64
	SLAMinutes     int
}

func EvaluateBurnRate(
	sample contracts.SLIMetricSample,
	lowVolumeDeferred bool,
	cfg contracts.SLOPolicyConfig,
) (BurnDecision, error) {
	if err := cfg.Validate(); err != nil {
		return BurnDecision{}, err
	}
	if lowVolumeDeferred {
		return BurnDecision{Classification: contracts.BurnClassSuppressedLowTraffic, ShouldDispatch: false}, nil
	}
	if sample.Long1hBurnMilli >= cfg.Critical.BurnRateMilli && sample.Short5mBurnMilli >= cfg.Critical.BurnRateMilli {
		return BurnDecision{
			Classification: contracts.BurnClassCritical, ShouldDispatch: true,
			Channel: contracts.AlertChannelPagerDuty, BurnRateMilli: sample.Long1hBurnMilli, SLAMinutes: 5,
		}, nil
	}
	if sample.Long6hBurnMilli >= cfg.Severe.BurnRateMilli && sample.Short30mBurnMilli >= cfg.Severe.BurnRateMilli {
		return BurnDecision{
			Classification: contracts.BurnClassSevere, ShouldDispatch: true,
			Channel: contracts.AlertChannelPagerDuty, BurnRateMilli: sample.Long6hBurnMilli, SLAMinutes: 15,
		}, nil
	}
	return evaluateSlowBurn(sample, cfg), nil
}

func evaluateSlowBurn(sample contracts.SLIMetricSample, cfg contracts.SLOPolicyConfig) BurnDecision {
	if sample.SlowLongBurnMilli >= cfg.Slow.BurnRateMilli && sample.SlowShortBurnMilli >= cfg.Slow.BurnRateMilli {
		return BurnDecision{
			Classification: contracts.BurnClassSlow, ShouldDispatch: true,
			Channel: contracts.AlertChannelJira, BurnRateMilli: sample.SlowLongBurnMilli, SLAMinutes: 0,
		}
	}
	return BurnDecision{Classification: contracts.BurnClassOK, ShouldDispatch: false}
}
