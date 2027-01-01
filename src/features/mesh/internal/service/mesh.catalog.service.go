/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SERVICE CATALOG SERVICE

  - One service: detail, versions, endpoints, peers, traffic, applied routes and health.
  - A service outside the principal's namespaces is not found, the same as a missing one.
*/
package service

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type target struct {
	ref     contracts.ServiceRef
	service contracts.Service
}

func errWindow(max int) error {
	return sharedErrors.NewValidationError("window must be a number of seconds from 1 to " + strconv.Itoa(max)).AtQuery("window")
}

func (s *MeshService) find(ctx context.Context, scope contracts.Scope, id string) (target, error) {
	ref, err := contracts.DecodeServiceID(id)
	if err != nil {
		return target{}, err
	}
	if err := s.requireMesh(ctx, scope); err != nil {
		return target{}, err
	}
	ns, err := s.cluster.Namespace(ctx, ref.Namespace)
	if err != nil || !s.settings.Policy.Visible(scope, ns) {
		return target{}, hidden(err)
	}
	found, err := s.cluster.Service(ctx, ref.Namespace, ref.Name)
	return target{ref: ref, service: toServiceView(found, s.settings.Policy.Enrolled(ns))}, err
}

func hidden(err error) error {
	if err != nil {
		return err
	}
	return sharedErrors.NewNotFoundError("service not found")
}

func (s *MeshService) Service(ctx context.Context, scope contracts.Scope, id string) (contracts.Service, error) {
	return traced(ctx, "service", func(ctx context.Context) (contracts.Service, error) {
		t, err := s.find(ctx, scope, id)
		return t.service, err
	})
}

func (s *MeshService) backingPods(ctx context.Context, t target) ([]ports.ClusterPod, error) {
	pods, err := s.cluster.Pods(ctx, t.ref.Namespace)
	return rules.Selected(pods.Items, t.ref.Namespace, t.service.Selector), err
}

func (s *MeshService) Versions(ctx context.Context, scope contracts.Scope, id string) ([]contracts.ServiceVersion, error) {
	return traced(ctx, "versions", func(ctx context.Context) ([]contracts.ServiceVersion, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return nil, err
		}
		pods, err := s.backingPods(ctx, t)
		if err != nil {
			return nil, err
		}
		subsets, err := s.matchingObjects(ctx, contracts.ResourceDestRule, t.ref)
		return groupVersions(pods, subsets), err
	})
}

func groupVersions(pods []ports.ClusterPod, destinationRules []ports.ClusterObject) []contracts.ServiceVersion {
	byVersion := map[string]contracts.ServiceVersion{}
	for _, pod := range pods {
		v := byVersion[rules.PodVersion(pod)]
		v.Version, v.Pods = rules.PodVersion(pod), v.Pods+1
		if pod.Ready {
			v.ReadyPods++
		}
		if pod.Sidecar != "" {
			v.SidecarPods++
		}
		for _, name := range subsetsOf(pod, destinationRules) {
			if !slices.Contains(v.Subsets, name) {
				v.Subsets = append(v.Subsets, name)
			}
		}
		byVersion[v.Version] = v
	}
	out := make([]contracts.ServiceVersion, 0, len(byVersion))
	for _, v := range byVersion {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b contracts.ServiceVersion) int { return strings.Compare(a.Version, b.Version) })
	return out
}

func subsetsOf(pod ports.ClusterPod, destinationRules []ports.ClusterObject) []string {
	var out []string
	for _, rule := range destinationRules {
		subsets, _ := rule.Spec["subsets"].([]any)
		for _, raw := range subsets {
			subset, _ := raw.(map[string]any)
			labels, _ := subset["labels"].(map[string]any)
			selector := map[string]string{}
			for k, v := range labels {
				selector[k], _ = v.(string)
			}
			if name, _ := subset["name"].(string); name != "" && rules.Matches(pod.Labels, selector) {
				out = append(out, name)
			}
		}
	}
	return out
}

func (s *MeshService) matchingObjects(ctx context.Context, resource string, ref contracts.ServiceRef) ([]ports.ClusterObject, error) {
	all, err := s.cluster.IstioObjects(ctx, resource, "")
	return slices.DeleteFunc(all, func(o ports.ClusterObject) bool {
		hosts, _ := o.Spec["hosts"].([]any)
		if host, ok := o.Spec["host"].(string); ok {
			hosts = []any{host}
		}
		return !slices.ContainsFunc(hosts, func(raw any) bool {
			host, _ := raw.(string)
			return rules.HostMatches(host, ref.Namespace, o.Namespace, ref, s.settings.ClusterDomain)
		})
	}), err
}

func (s *MeshService) Routes(ctx context.Context, scope contracts.Scope, id string) ([]contracts.Route, error) {
	return traced(ctx, "routes", func(ctx context.Context) ([]contracts.Route, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return nil, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return nil, err
		}
		out := []contracts.Route{}
		for resource, kind := range map[string]string{contracts.ResourceVirtualSvc: "VirtualService", contracts.ResourceDestRule: "DestinationRule"} {
			objects, err := s.matchingObjects(ctx, resource, t.ref)
			if err != nil {
				return nil, err
			}
			for _, o := range objects {
				if v.visible[o.Namespace] {
					out = append(out, contracts.Route{Kind: kind, Namespace: o.Namespace, Name: o.Name, Spec: o.Spec})
				}
			}
		}
		slices.SortFunc(out, func(a, b contracts.Route) int { return strings.Compare(RouteKey(a), RouteKey(b)) })
		return out, nil
	})
}

func RouteKey(r contracts.Route) string {
	return r.Kind + "/" + r.Namespace + "/" + r.Name
}

func (s *MeshService) Endpoints(ctx context.Context, scope contracts.Scope, id string) ([]contracts.Endpoint, error) {
	return traced(ctx, "endpoints", func(ctx context.Context) ([]contracts.Endpoint, error) {
		t, err := s.find(ctx, scope, id)
		if err != nil {
			return nil, err
		}
		found, err := s.cluster.Endpoints(ctx, t.ref.Namespace, t.ref.Name)
		out := make([]contracts.Endpoint, 0, len(found))
		for _, e := range found {
			out = append(out, contracts.Endpoint{Address: e.Address, Pod: e.Pod, Node: e.Node, Ready: e.Ready})
		}
		slices.SortFunc(out, func(a, b contracts.Endpoint) int { return strings.Compare(a.Address, b.Address) })
		return out, err
	})
}

func (s *MeshService) CheckNamespace(ctx context.Context, scope contracts.Scope, name string) error {
	if err := s.checkCluster(scope); err != nil {
		return err
	}
	ns, err := s.cluster.Namespace(ctx, name)
	if err != nil || !s.settings.Policy.Visible(scope, ns) {
		return hiddenNamespace(err)
	}
	return nil
}

func hiddenNamespace(err error) error {
	if err != nil {
		return err
	}
	return sharedErrors.NewNotFoundError("namespace not found")
}

func (s *MeshService) ReadyEndpoints(ctx context.Context, clusterID string, ref contracts.ServiceRef, subset string) (int, error) {
	return traced(ctx, "ready_endpoints", func(ctx context.Context) (int, error) {
		if err := s.checkCluster(contracts.Scope{ClusterID: clusterID}); err != nil {
			return 0, err
		}
		found, err := s.cluster.Endpoints(ctx, ref.Namespace, ref.Name)
		ready := 0
		for _, e := range found {
			if e.Ready {
				ready++
			}
		}
		if err != nil || ready == 0 || subset == "" {
			return ready, err
		}
		return s.readySubsetPods(ctx, ref, subset)
	})
}

func (s *MeshService) readySubsetPods(ctx context.Context, ref contracts.ServiceRef, subset string) (int, error) {
	svc, err := s.cluster.Service(ctx, ref.Namespace, ref.Name)
	if err != nil {
		return 0, err
	}
	pods, err := s.backingPods(ctx, target{ref: ref, service: toServiceView(svc, false)})
	if err != nil {
		return 0, err
	}
	destinationRules, err := s.matchingObjects(ctx, contracts.ResourceDestRule, ref)
	ready := 0
	for _, pod := range pods {
		if pod.Ready && slices.Contains(subsetsOf(pod, destinationRules), subset) {
			ready++
		}
	}
	return ready, err
}

func (s *MeshService) ResolveHost(host, namespace string) contracts.ServiceRef {
	return rules.ResolveHost(host, namespace, s.settings.ClusterDomain)
}
