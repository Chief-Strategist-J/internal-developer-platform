package tests

import (
	"testing"

	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
)

func TestRequiredCanaryRequests(t *testing.T) {
	cases := []struct {
		planMin   int
		threshold float64
		want      float64
	}{{0, 1, 300}, {0, 5, 60}, {0, 0.7, 429}, {0, 0, 1}, {25, 1, 25}}
	for _, c := range cases {
		if got := rules.RequiredCanaryRequests(c.planMin, c.threshold); got != c.want {
			t.Errorf("RequiredCanaryRequests(%d, %v) = %v, want %v", c.planMin, c.threshold, got, c.want)
		}
	}
}
