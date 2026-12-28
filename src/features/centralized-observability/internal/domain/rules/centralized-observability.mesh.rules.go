/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH RULES (V.3 role 07)

  - Cluster, window, step and namespace visibility rules. Anything not visible is not found.
*/
package rules

import (
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func BoundText(text string, limit int) string {
	out, _ := cutValue(RedactText(text), limit)
	return out
}

func MeshCluster(clusterID string, known []string) error {
	if !slices.Contains(known, clusterID) {
		return sharedErrors.NewNotFoundError("cluster not found")
	}
	return nil
}

func MeshWindow(q contracts.MeshQuery, s contracts.MeshSettings, maxWindow time.Duration) error {
	if q.Span() <= 0 || q.Span() > maxWindow {
		return contracts.QueryIssue(contracts.QueryParamFrom, "time range is empty or wider than the maximum window", contracts.RuleValidation)
	}
	if q.StepSeconds < 1 || q.StepSeconds > s.MaxStepSeconds {
		return contracts.QueryIssue("stepSeconds", "stepSeconds is out of range", contracts.RuleValidation)
	}
	return nil
}

func MeshNamespaces(q contracts.MeshQuery, visible []string) ([]string, bool, error) {
	if q.Namespace != "" {
		if !slices.Contains(visible, q.Namespace) {
			return nil, false, sharedErrors.NewNotFoundError("namespace not found")
		}
		return []string{q.Namespace}, true, nil
	}
	if q.Platform {
		return nil, true, nil
	}
	return visible, len(visible) > 0, nil
}
