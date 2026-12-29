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

func TestBreachesFullSample(t *testing.T) {
	cases := []struct {
		name               string
		requests, errorPct float64
		want               bool
	}{{"all failing", 200, 100, true}, {"four failures", 200, 2, true}, {"one failure", 100, 1, false}, {"no traffic", 0, 0, false}}
	for _, c := range cases {
		if got := rules.BreachesFullSample(c.requests, c.errorPct, 1, 300); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
