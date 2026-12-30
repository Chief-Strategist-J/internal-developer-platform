package tests

import (
	"testing"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
)

func TestIsAppRoute(t *testing.T) {
	own := contracts.RouteDestination{Host: "web", Port: 80, Weight: rules.FullWeight}
	route := func(d ...contracts.RouteDestination) contracts.Route { return contracts.Route{Destinations: d} }
	if !rules.IsAppRoute([]contracts.Route{route(own)}, "web") {
		t.Fatal("the route a deployment writes must be replaceable")
	}
	split := contracts.RouteDestination{Host: "web", Subset: "canary", Weight: 10}
	for name, routes := range map[string][]contracts.Route{
		"extra path":    {route(own), route(own)},
		"traffic split": {route(own, split)},
		"other service": {route(contracts.RouteDestination{Host: "api", Weight: rules.FullWeight})},
	} {
		if rules.IsAppRoute(routes, "web") {
			t.Errorf("%s: hand-made route must be kept", name)
		}
	}
}

func TestRepublishAndClusterRules(t *testing.T) {
	if !rules.ChangeNeverApplied(contracts.ChangeStateFailed) || rules.ChangeNeverApplied(contracts.ChangeStateSucceeded) || rules.ChangeNeverApplied(contracts.ChangeStateCommitting) {
		t.Fatal("only a change that never applied is written again")
	}
	own := []string{"default", "local"}
	if !rules.SameCluster("default", "local", own) || !rules.SameCluster("east", "east", own) || rules.SameCluster("default", "east", own) {
		t.Fatal("only the platform's own cluster ids are aliases")
	}
}
