/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh TRAFFIC RULES

  - Aggregates request rates into peers and totals. A server error is a 5xx or a request with no response.
*/
package rules

import (
	"slices"
	"strings"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
)

type rate struct {
	total  float64
	failed float64
}

func (r rate) add(flow ports.Flow) rate {
	r.total += flow.RequestsPerSecond
	if strings.HasPrefix(flow.ResponseCode, "5") || flow.ResponseCode == "0" {
		r.failed += flow.RequestsPerSecond
	}
	return r
}

func (r rate) errorRatio() *float64 {
	if r.total == 0 {
		return nil
	}
	ratio := r.failed / r.total
	return &ratio
}

func Totals(flows []ports.Flow) (*float64, *float64, map[string]float64) {
	var sum rate
	codes := map[string]float64{}
	for _, flow := range flows {
		sum = sum.add(flow)
		codes[flow.ResponseCode] += flow.RequestsPerSecond
	}
	total := sum.total
	return &total, sum.errorRatio(), codes
}

func Peers(flows []ports.Flow, key func(ports.Flow) (string, string)) []contracts.Peer {
	sums := map[[2]string]rate{}
	for _, flow := range flows {
		namespace, name := key(flow)
		id := [2]string{namespace, name}
		sums[id] = sums[id].add(flow)
	}
	out := make([]contracts.Peer, 0, len(sums))
	for id, sum := range sums {
		out = append(out, contracts.Peer{Namespace: id[0], Name: id[1], RequestsPerSecond: sum.total, ErrorRatio: sum.errorRatio()})
	}
	slices.SortFunc(out, func(a, b contracts.Peer) int {
		return strings.Compare(a.Namespace+"/"+a.Name, b.Namespace+"/"+b.Name)
	})
	return out
}

func Edges(flows []ports.Flow, visible map[string]bool) []contracts.Edge {
	sums := map[[4]string]rate{}
	for _, f := range flows {
		if visible[f.SourceNamespace] && visible[f.DestinationNamespace] {
			id := [4]string{f.SourceNamespace, f.SourceWorkload, f.DestinationNamespace, f.DestinationService}
			sums[id] = sums[id].add(f)
		}
	}
	out := make([]contracts.Edge, 0, len(sums))
	for id, sum := range sums {
		out = append(out, contracts.Edge{
			SourceNamespace: id[0], SourceWorkload: id[1], TargetID: contracts.EncodeServiceID(id[2], id[3]),
			RequestsPerSecond: sum.total, ErrorRatio: sum.errorRatio(),
		})
	}
	slices.SortFunc(out, func(a, b contracts.Edge) int {
		return strings.Compare(a.SourceNamespace+a.SourceWorkload+a.TargetID, b.SourceNamespace+b.SourceWorkload+b.TargetID)
	})
	return out
}
