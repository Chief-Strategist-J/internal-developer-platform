/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGY CATALOG CONTRACT (V.3 role 04, DC-75)

 1. Purpose:
    - Read model of the global strategy_catalog reference table: each strategy kind with its standard parameters.
    - plan_strategy_type is the ONE mapping between a plan kind and the orchestrator strategy text (the catalog key).
 2. Invariants:
    - Read-only to the feature; zero inline comments below this header.
*/
package contracts

const (
	CatalogDefaultReplicasKey = "defaultReplicas"
	MaxPlanReplicas           = 1000
)

type CatalogEntry struct {
	Key              string         `json:"key"`
	DisplayName      string         `json:"displayName"`
	Description      string         `json:"description"`
	PlanStrategyType string         `json:"planStrategyType,omitempty"`
	Parameters       map[string]any `json:"parameters"`
	SortOrder        int            `json:"sortOrder"`
}

func CatalogReplicas(entries []CatalogEntry, planType StrategyType) int {
	for _, e := range entries {
		if e.PlanStrategyType != string(planType) {
			continue
		}
		if v, ok := e.Parameters[CatalogDefaultReplicasKey].(float64); ok && v >= 1 {
			return int(v)
		}
	}
	return 0
}

func CatalogKey(entries []CatalogEntry, planType StrategyType) string {
	for _, e := range entries {
		if e.PlanStrategyType == string(planType) {
			return e.Key
		}
	}
	return ""
}
