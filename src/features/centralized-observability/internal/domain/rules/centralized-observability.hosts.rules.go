/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HOT HOSTS RULES (V.3 role 09, BR-HOST-01..03)

 1. Role:
    - Matches metric instances to registered servers and ranks them by CPU.
 2. Invariants:
    - The above-line count covers the whole fleet, not only the top N. Zero inline comments below this header.
*/
package rules

import (
	"cmp"
	"net"
	"slices"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

func hostOf(instance string) string {
	if host, _, err := net.SplitHostPort(instance); err == nil {
		return host
	}
	return instance
}

func RankHosts(report *contracts.HotHostsReport, loads []contracts.HostLoad, servers []contracts.RegisteredHost, topN int) {
	byHost, measured := map[string]contracts.RegisteredHost{}, map[string]bool{}
	for _, s := range servers {
		byHost[s.Host] = s
	}
	for i := range loads {
		if s, ok := byHost[hostOf(loads[i].Instance)]; ok {
			loads[i].ServerID, loads[i].Name, measured[s.ID] = &s.ID, s.Name, true
		} else {
			report.TotalHosts++
		}
		if loads[i].AboveAlert = loads[i].CPUPercent >= float64(report.AlertPercent); loads[i].AboveAlert {
			report.AboveCount++
		}
	}
	report.TotalHosts += len(servers)
	report.WithoutMetrics = len(servers) - len(measured)
	slices.SortFunc(loads, func(a, b contracts.HostLoad) int {
		return cmp.Or(cmp.Compare(b.CPUPercent, a.CPUPercent), cmp.Compare(a.Instance, b.Instance))
	})
	report.Hosts = loads[:min(topN, len(loads))]
}
