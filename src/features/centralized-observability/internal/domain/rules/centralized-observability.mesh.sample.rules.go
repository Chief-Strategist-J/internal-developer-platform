/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TRAFFIC SAMPLE RULES (V.3 role 07)

  - The newest error ratio and P99 latency; no samples is unknown, never zero.
  - A destination host is a short name, name.namespace or a cluster-local FQDN.
*/
package rules

import (
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

const (
	latencyLabel = "quantile"
	latencyP99   = "p99"
)

func TrafficSample(failed, latency []contracts.MeshSeries) (contracts.MeshTrafficSample, bool) {
	ratio, hasRatio := latest(failed, "", "")
	p99, hasLatency := latest(latency, latencyLabel, latencyP99)
	return contracts.MeshTrafficSample{ErrorRatio: ratio, P99LatencyMs: p99}, hasRatio && hasLatency
}

func latest(series []contracts.MeshSeries, label, value string) (float64, bool) {
	for _, s := range series {
		if (label == "" || s.Labels[label] == value) && len(s.Points) > 0 {
			return s.Points[len(s.Points)-1].Value, true
		}
	}
	return 0, false
}

func HostService(host, namespace string) (string, string) {
	name, rest, found := strings.Cut(host, ".")
	if found {
		namespace, _, _ = strings.Cut(rest, ".")
	}
	return name, namespace
}
