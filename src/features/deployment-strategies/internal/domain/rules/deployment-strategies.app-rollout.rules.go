/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT RULES

  - Pure checks for the create request, the traffic split and which states accept each operator action.
*/
package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
)

var (
	environmentPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	dnsLabelPattern    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	appIDPattern       = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
)

func ValidAppID(appID string) bool { return appIDPattern.MatchString(appID) }

func ValidateAppRollout(req contracts.CreateAppRolloutRequest) error {
	switch {
	case strings.TrimSpace(req.PlanID) == "" || strings.TrimSpace(req.ClusterID) == "":
		return fmt.Errorf("planId and clusterId are required")
	case !environmentPattern.MatchString(req.Environment):
		return fmt.Errorf("environment is not valid")
	case !dnsLabelPattern.MatchString(req.Namespace):
		return fmt.Errorf("namespace is not a DNS label")
	case req.DeployRunID == "" && !dnsLabelPattern.MatchString(req.WorkloadID):
		return fmt.Errorf("workloadId must be a DNS label when deployRunId is absent")
	case req.DeployRunID == "" && strings.TrimSpace(req.TargetImage) == "":
		return fmt.Errorf("targetImage is required when deployRunId is absent")
	}
	return nil
}

func ValidateDestinations(destinations []contracts.WeightedDestination) error {
	seen, total := map[string]bool{}, 0
	for _, d := range destinations {
		if d.Subset != contracts.SubsetStable && d.Subset != contracts.SubsetCanary {
			return fmt.Errorf("subset must be %s or %s", contracts.SubsetStable, contracts.SubsetCanary)
		}
		if seen[d.Subset] || d.Weight < 0 || d.Weight > contracts.TotalWeight {
			return fmt.Errorf("each subset appears once with a weight from 0 to %d", contracts.TotalWeight)
		}
		seen[d.Subset], total = true, total+d.Weight
	}
	if len(seen) != 2 || total != contracts.TotalWeight {
		return fmt.Errorf("both subsets are required and weights must sum to %d", contracts.TotalWeight)
	}
	return nil
}

func CanaryWeight(destinations []contracts.WeightedDestination) int {
	for _, d := range destinations {
		if d.Subset == contracts.SubsetCanary {
			return d.Weight
		}
	}
	return 0
}

type RolloutAction string

const (
	ActionPause    RolloutAction = "pause"
	ActionResume   RolloutAction = "resume"
	ActionPromote  RolloutAction = "promote"
	ActionAbort    RolloutAction = "abort"
	ActionRollback RolloutAction = "rollback"
	ActionTraffic  RolloutAction = "set traffic"
)

var actionStates = map[RolloutAction][]contracts.RolloutStatus{
	ActionPause:   {contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing},
	ActionResume:  {contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused},
	ActionPromote: {contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused},
	ActionTraffic: {contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused},
	ActionAbort:   {contracts.RolloutStatusInitializing, contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused, contracts.RolloutStatusPromoting},
	ActionRollback: {
		contracts.RolloutStatusInitializing, contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing,
		contracts.RolloutStatusPaused, contracts.RolloutStatusPromoting, contracts.RolloutStatusAborting,
	},
}

func AllowAction(action RolloutAction, status contracts.RolloutStatus) error {
	if !slices.Contains(actionStates[action], status) {
		return fmt.Errorf("cannot %s a rollout in state %s", action, status)
	}
	return nil
}
