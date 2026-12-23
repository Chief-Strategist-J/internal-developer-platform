package rules

import "testing"

func TestBalancedQuery(t *testing.T) {
	for query, want := range map[string]bool{
		`sum(rate(http_requests_total{job="a)"}[5m]))`: true,
		`sum(rate(http_requests_total[5m])`:            false,
		`up{job="a}`:                                   false,
		`a]`:                                           false,
	} {
		if got := balancedQuery(query); got != want {
			t.Errorf("balancedQuery(%q) = %v, want %v", query, got, want)
		}
	}
}
