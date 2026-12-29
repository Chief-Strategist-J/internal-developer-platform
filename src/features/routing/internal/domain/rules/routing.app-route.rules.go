/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION ROUTE OWNERSHIP

  - A deployment may only replace a virtual service that still has the single-destination shape it writes.
  - Zero inline comments below this header.
*/
package rules

import "internal-developer-platform/src/features/routing/internal/contracts"

const (
	FullWeight     = 100
	MatchURIPrefix = "URI_PREFIX"
)

func IsAppRoute(routes []contracts.Route, service string) bool {
	if len(routes) != 1 || routes[0].Name != "" || len(routes[0].Matches) > 1 || len(routes[0].Destinations) != 1 {
		return false
	}
	for _, m := range routes[0].Matches {
		if m.Kind != MatchURIPrefix || m.Key != "" {
			return false
		}
	}
	d := routes[0].Destinations[0]
	return d.Host == service && d.Subset == "" && d.Weight == FullWeight
}
