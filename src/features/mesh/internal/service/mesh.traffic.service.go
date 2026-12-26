/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh TRAFFIC SERVICE

  - Traffic, callers, dependencies and health of one service from Istio request telemetry.
  - Peers in namespaces the principal cannot see are left out.
*/
package service

import (
	"context"
	"slices"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
)

func inbound(ref contracts.ServiceRef, window int) ports.FlowFilter {
	return ports.FlowFilter{DestinationNamespace: ref.Namespace, DestinationService: ref.Name, WindowSeconds: window}
}

func (s *MeshService) Traffic(ctx context.Context, scope contracts.Scope, id string, window int) (contracts.Traffic, error) {
	return traced(ctx, "traffic", func(ctx context.Context) (contracts.Traffic, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return contracts.Traffic{}, err
		}
		telemetry, flows, err := s.flows(ctx, inbound(t.ref, window))
		out := contracts.Traffic{Telemetry: telemetry, ByResponseCode: map[string]float64{}}
		if telemetry.Collected {
			out.RequestsPerSecond, out.ErrorRatio, out.ByResponseCode = rules.Totals(flows)
		}
		return out, err
	})
}

func (s *MeshService) Callers(ctx context.Context, scope contracts.Scope, id string, window int) (contracts.PeerList, error) {
	return traced(ctx, "callers", func(ctx context.Context) (contracts.PeerList, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return contracts.PeerList{}, err
		}
		telemetry, flows, err := s.flows(ctx, inbound(t.ref, window))
		if err != nil {
			return contracts.PeerList{}, err
		}
		peers := rules.Peers(flows, func(f ports.Flow) (string, string) { return f.SourceNamespace, f.SourceWorkload })
		return s.peerList(ctx, scope, telemetry, peers)
	})
}

func (s *MeshService) Dependencies(ctx context.Context, scope contracts.Scope, id string, window int) (contracts.PeerList, error) {
	return traced(ctx, "dependencies", func(ctx context.Context) (contracts.PeerList, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return contracts.PeerList{}, err
		}
		pods, err := s.backingPods(ctx, t)
		if err != nil {
			return contracts.PeerList{}, err
		}
		var names []string
		for _, w := range rules.Workloads(pods) {
			names = append(names, w.Name)
		}
		telemetry, flows, err := s.outbound(ctx, t.ref.Namespace, slices.Compact(names), window)
		if err != nil {
			return contracts.PeerList{}, err
		}
		peers := rules.Peers(flows, func(f ports.Flow) (string, string) { return f.DestinationNamespace, f.DestinationService })
		for i := range peers {
			peers[i].ID = contracts.EncodeServiceID(peers[i].Namespace, peers[i].Name)
		}
		return s.peerList(ctx, scope, telemetry, peers)
	})
}

func (s *MeshService) outbound(ctx context.Context, namespace string, workloads []string, window int) (contracts.Telemetry, []ports.Flow, error) {
	telemetry, flows, err := s.flows(ctx, ports.FlowFilter{SourceNamespace: namespace, SourceWorkloads: workloads, WindowSeconds: window})
	if len(workloads) == 0 {
		flows = nil
	}
	return telemetry, flows, err
}

func (s *MeshService) peerList(ctx context.Context, scope contracts.Scope, telemetry contracts.Telemetry, peers []contracts.Peer) (contracts.PeerList, error) {
	v, err := s.visibleView(ctx, scope)
	peers = slices.DeleteFunc(peers, func(p contracts.Peer) bool { return !scope.Platform && !v.visible[p.Namespace] })
	return contracts.PeerList{Telemetry: telemetry, Items: peers}, err
}

func (s *MeshService) Health(ctx context.Context, scope contracts.Scope, id string, window int) (contracts.Health, error) {
	return traced(ctx, "health", func(ctx context.Context) (contracts.Health, error) {
		traffic, err := s.Traffic(ctx, scope, id, window)
		if err != nil {
			return contracts.Health{}, err
		}
		endpoints, err := s.Endpoints(ctx, scope, id)
		if err != nil {
			return contracts.Health{}, err
		}
		versions, err := s.Versions(ctx, scope, id)
		out := contracts.Health{Endpoints: len(endpoints), ErrorRatio: traffic.ErrorRatio, Telemetry: traffic.Telemetry}
		for _, e := range endpoints {
			if e.Ready {
				out.ReadyEndpoints++
			}
		}
		for _, v := range versions {
			out.Pods, out.SidecarPods = out.Pods+v.Pods, out.SidecarPods+v.SidecarPods
		}
		out.Status = rules.HealthStatus(out.ReadyEndpoints, out.Endpoints)
		return out, err
	})
}
