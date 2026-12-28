/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh OVERVIEW SERVICE

  - Summary, proxy versions, capabilities and the service graph built from real request telemetry.
*/
package service

import (
	"context"
	"maps"
	"slices"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
)

func (s *MeshService) Overview(ctx context.Context, scope contracts.Scope) (contracts.Overview, error) {
	return traced(ctx, "overview", func(ctx context.Context) (contracts.Overview, error) {
		status, err := s.Status(ctx, scope)
		if err != nil || !status.Installed {
			return contracts.Overview{}, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return contracts.Overview{}, err
		}
		pods, podsCut, err := s.visiblePods(ctx, v)
		if err != nil {
			return contracts.Overview{}, err
		}
		services, servicesCut, err := s.visibleServices(ctx, v)
		out := s.summarize(v, pods)
		out.Services, out.Version = len(services), status.Components[0].Version
		out.Truncated = v.truncated || podsCut || servicesCut
		return out, err
	})
}

func (s *MeshService) summarize(v view, pods []ports.ClusterPod) contracts.Overview {
	out := contracts.Overview{Installed: true, Namespaces: len(v.namespaces), Workloads: len(rules.Workloads(pods)), Pods: len(pods)}
	for _, ns := range v.namespaces {
		if s.settings.Policy.Enrolled(ns) {
			out.EnrolledNamespaces++
		}
	}
	for _, pod := range pods {
		if pod.Sidecar != "" {
			out.SidecarPods++
		}
	}
	return out
}

func (s *MeshService) Version(ctx context.Context, scope contracts.Scope) (contracts.Version, error) {
	return traced(ctx, "version", func(ctx context.Context) (contracts.Version, error) {
		if err := s.requireMesh(ctx, scope); err != nil {
			return contracts.Version{}, err
		}
		status, err := s.Status(ctx, scope)
		if err != nil {
			return contracts.Version{}, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return contracts.Version{}, err
		}
		pods, _, err := s.visiblePods(ctx, v)
		return contracts.Version{ControlPlane: status.Components[0].Version, Proxies: proxyVersions(pods)}, err
	})
}

func proxyVersions(pods []ports.ClusterPod) []contracts.ProxyVersion {
	counts := map[string]int{}
	for _, pod := range pods {
		if pod.Sidecar != "" {
			counts[rules.ImageVersion(pod.Sidecar)]++
		}
	}
	out := make([]contracts.ProxyVersion, 0, len(counts))
	for _, version := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, contracts.ProxyVersion{Version: version, Count: counts[version]})
	}
	return out
}

func (s *MeshService) Capabilities(ctx context.Context, scope contracts.Scope) (contracts.Capabilities, error) {
	return traced(ctx, "capabilities", func(ctx context.Context) (contracts.Capabilities, error) {
		status, err := s.Status(ctx, scope)
		if err != nil {
			return contracts.Capabilities{}, err
		}
		collected, _, err := s.telemetry.Availability(ctx)
		out := contracts.Capabilities{Installed: status.Installed, TelemetryCollected: collected}
		out.IngressGateway = slices.ContainsFunc(status.Components, func(c contracts.Component) bool { return c.Role == "ingress-gateway" })
		switch {
		case !status.Installed:
			out.EnrollBlockedBy = "Istio is not installed."
		case !scope.Platform:
			out.EnrollBlockedBy = "Only a PlatformAdmin can change enrollment."
		case s.settings.Policy.NeedsApproval():
			out.EnrollBlockedBy = "This environment needs a network-change approval."
		}
		out.CanEnroll = out.EnrollBlockedBy == ""
		return out, err
	})
}

func (s *MeshService) window(ctx context.Context, requested int) (int, error) {
	limits, err := s.store.Limits(ctx)
	if err != nil || requested == 0 {
		return limits.DefaultWindowSeconds, err
	}
	if requested < 0 || requested > limits.MaxWindowSeconds {
		return 0, errWindow(limits.MaxWindowSeconds)
	}
	return requested, nil
}

func (s *MeshService) flows(ctx context.Context, filter ports.FlowFilter) (contracts.Telemetry, []ports.Flow, error) {
	window, err := s.window(ctx, filter.WindowSeconds)
	if err != nil {
		return contracts.Telemetry{}, nil, err
	}
	collected, reason, err := s.telemetry.Availability(ctx)
	if err != nil || !collected {
		return contracts.Telemetry{Reason: reason}, nil, err
	}
	filter.WindowSeconds = window
	flows, err := s.telemetry.Flows(ctx, filter)
	return contracts.Telemetry{Collected: true, WindowSeconds: window}, flows, err
}

func (s *MeshService) Topology(ctx context.Context, scope contracts.Scope, window int) (contracts.Topology, error) {
	return traced(ctx, "topology", func(ctx context.Context) (contracts.Topology, error) {
		services, err := s.Services(ctx, scope, "")
		if err != nil {
			return contracts.Topology{}, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return contracts.Topology{}, err
		}
		telemetry, flows, err := s.flows(ctx, ports.FlowFilter{WindowSeconds: window})
		out := contracts.Topology{Telemetry: telemetry, Nodes: []contracts.Node{}, Edges: rules.Edges(flows, v.visible)}
		for _, svc := range services {
			out.Nodes = append(out.Nodes, contracts.Node{ID: svc.ID, Namespace: svc.Namespace, Name: svc.Name})
		}
		return out, err
	})
}
