/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER, NETWORK PART (V.3 role 15)

 1. Role:
    - Services with endpoint readiness, ingresses with reachable URLs, network policies.
 2. Invariants:
    - TLS secret NAMES only; no secret value is read. Gateway API routes and certificate expiry are not read (no client).
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"fmt"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (a *ClusterInfoAdapter) Services(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ServiceInfo], error) {
	return collect(ctx, a, namespaces, a.listServices)
}

func (a *ClusterInfoAdapter) listServices(ctx context.Context, ns string) ([]contracts.ServiceInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *corev1.ServiceList
	var slices *discoveryv1.EndpointSliceList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		if list, e = cs.CoreV1().Services(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)}); e != nil {
			return e
		}
		slices, e = cs.DiscoveryV1().EndpointSlices(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	ready, notReady := endpointCounts(slices.Items)
	out := make([]contracts.ServiceInfo, 0, len(list.Items))
	for _, s := range list.Items {
		info := toServiceInfo(s)
		info.EndpointsReady, info.EndpointsNotReady = ready[s.Name], notReady[s.Name]
		out = append(out, info)
	}
	return out, list.Continue != "", nil
}

func endpointCounts(slices []discoveryv1.EndpointSlice) (map[string]int, map[string]int) {
	ready, notReady := map[string]int{}, map[string]int{}
	for _, slice := range slices {
		name := slice.Labels[contracts.LabelServiceName]
		for _, ep := range slice.Endpoints {
			if ep.Conditions.Ready == nil || *ep.Conditions.Ready {
				ready[name]++
			} else {
				notReady[name]++
			}
		}
	}
	return ready, notReady
}

func toServiceInfo(s corev1.Service) contracts.ServiceInfo {
	out := contracts.ServiceInfo{
		Namespace: s.Namespace, Name: s.Name, Type: string(s.Spec.Type), ClusterIP: s.Spec.ClusterIP,
		ExternalIPs: append([]string{}, s.Spec.ExternalIPs...), LoadBalancerIngress: []string{},
		Ports: []contracts.ServicePortInfo{}, Selector: s.Spec.Selector,
		DNSName: fmt.Sprintf("%s.%s.%s", s.Name, s.Namespace, contracts.ServiceDNSSuffix),
	}
	for _, in := range s.Status.LoadBalancer.Ingress {
		out.LoadBalancerIngress = append(out.LoadBalancerIngress, firstNonEmpty(in.IP, in.Hostname))
	}
	for _, p := range s.Spec.Ports {
		out.Ports = append(out.Ports, contracts.ServicePortInfo{Name: p.Name, Port: p.Port, TargetPort: p.TargetPort.String(), Protocol: string(p.Protocol), NodePort: p.NodePort})
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *ClusterInfoAdapter) Ingresses(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.IngressInfo], error) {
	return collect(ctx, a, namespaces, a.listIngresses)
}

func (a *ClusterInfoAdapter) listIngresses(ctx context.Context, ns string) ([]contracts.IngressInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *networkingv1.IngressList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.NetworkingV1().Ingresses(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.IngressInfo, 0, len(list.Items))
	for _, ing := range list.Items {
		out = append(out, toIngressInfo(ing))
	}
	return out, list.Continue != "", nil
}

func toIngressInfo(ing networkingv1.Ingress) contracts.IngressInfo {
	out := contracts.IngressInfo{
		Namespace: ing.Namespace, Name: ing.Name, Address: []string{}, Rules: []contracts.IngressRuleInfo{},
		TLS: []contracts.IngressTLSInfo{}, URLs: []string{},
	}
	if ing.Spec.IngressClassName != nil {
		out.Class = *ing.Spec.IngressClassName
	}
	for _, in := range ing.Status.LoadBalancer.Ingress {
		out.Address = append(out.Address, firstNonEmpty(in.IP, in.Hostname))
	}
	tlsHosts := map[string]bool{}
	for _, t := range ing.Spec.TLS {
		out.TLS = append(out.TLS, contracts.IngressTLSInfo{Hosts: append([]string{}, t.Hosts...), SecretName: t.SecretName})
		for _, h := range t.Hosts {
			tlsHosts[h] = true
		}
	}
	out.Rules, out.URLs = ingressRules(ing.Spec.Rules, tlsHosts)
	return out
}

func ingressRules(rules []networkingv1.IngressRule, tlsHosts map[string]bool) ([]contracts.IngressRuleInfo, []string) {
	infos, urls := []contracts.IngressRuleInfo{}, []string{}
	for _, r := range rules {
		if r.HTTP == nil {
			infos = append(infos, contracts.IngressRuleInfo{Host: r.Host})
			continue
		}
		for _, p := range r.HTTP.Paths {
			infos = append(infos, contracts.IngressRuleInfo{Host: r.Host, Path: p.Path, PathType: pathType(p.PathType), Service: backendName(p.Backend), Port: backendPort(p.Backend)})
			if r.Host != "" {
				urls = append(urls, ingressURL(r.Host, p.Path, tlsHosts[r.Host]))
			}
		}
	}
	return infos, urls
}

func ingressURL(host, path string, secure bool) string {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	return scheme + "://" + host + path
}

func pathType(t *networkingv1.PathType) string {
	if t == nil {
		return ""
	}
	return string(*t)
}

func backendName(b networkingv1.IngressBackend) string {
	if b.Service == nil {
		return ""
	}
	return b.Service.Name
}

func backendPort(b networkingv1.IngressBackend) string {
	if b.Service == nil {
		return ""
	}
	if b.Service.Port.Name != "" {
		return b.Service.Port.Name
	}
	return fmt.Sprintf("%d", b.Service.Port.Number)
}

func (a *ClusterInfoAdapter) NetworkPolicies(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.NetworkPolicyInfo], error) {
	return collect(ctx, a, namespaces, a.listPolicies)
}

func (a *ClusterInfoAdapter) listPolicies(ctx context.Context, ns string) ([]contracts.NetworkPolicyInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *networkingv1.NetworkPolicyList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.NetworkingV1().NetworkPolicies(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.NetworkPolicyInfo, 0, len(list.Items))
	for _, p := range list.Items {
		out = append(out, toPolicyInfo(p))
	}
	return out, list.Continue != "", nil
}

func toPolicyInfo(p networkingv1.NetworkPolicy) contracts.NetworkPolicyInfo {
	out := contracts.NetworkPolicyInfo{
		Namespace: p.Namespace, Name: p.Name, PodSelector: p.Spec.PodSelector.MatchLabels, PolicyTypes: effectivePolicyTypes(p.Spec),
		IngressRules: len(p.Spec.Ingress), EgressRules: len(p.Spec.Egress),
		SelectsAllPods: len(p.Spec.PodSelector.MatchLabels) == 0 && len(p.Spec.PodSelector.MatchExpressions) == 0,
	}
	return out
}

func effectivePolicyTypes(spec networkingv1.NetworkPolicySpec) []string {
	if len(spec.PolicyTypes) == 0 {
		types := []string{contracts.PolicyTypeIngress}
		if len(spec.Egress) > 0 {
			types = append(types, contracts.PolicyTypeEgress)
		}
		return types
	}
	out := []string{}
	for _, t := range spec.PolicyTypes {
		out = append(out, string(t))
	}
	return out
}
