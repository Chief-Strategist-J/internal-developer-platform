/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NETWORK & STORAGE OPERATIONS ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go operations for Section 8 (services CRUD, ingress detail, endpoints/EndpointSlices)
    and Section 9 (PVC detail and delete).
 2. Invariants:
    - TLS secret names only; no secret contents read.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func (a *ClusterInfoAdapter) GetService(ctx context.Context, namespace, name string) (contracts.ServiceInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	var svc *corev1.Service
	var slices *discoveryv1.EndpointSliceList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		svc, e = cs.CoreV1().Services(namespace).Get(c, name, metav1.GetOptions{})
		if e != nil {
			return e
		}
		opts := metav1.ListOptions{LabelSelector: contracts.LabelServiceName + "=" + name, Limit: int64(a.params.MaxItems)}
		slices, e = cs.DiscoveryV1().EndpointSlices(namespace).List(c, opts)
		return e
	})
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	ready, notReady := endpointCounts(slices.Items)
	info := toServiceInfo(*svc)
	info.EndpointsReady, info.EndpointsNotReady = ready[svc.Name], notReady[svc.Name]
	return info, nil
}

func (a *ClusterInfoAdapter) CreateService(ctx context.Context, req contracts.CreateServiceRequest, dryRun bool) (contracts.ServiceInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	svc := buildCoreService(req)
	var created *corev1.Service
	err = a.call(ctx, false, func(c context.Context) (e error) {
		created, e = cs.CoreV1().Services(req.Namespace).Create(c, svc, createOptions(dryRun))
		return e
	})
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	return toServiceInfo(*created), nil
}

func buildCoreService(req contracts.CreateServiceRequest) *corev1.Service {
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceType(req.Type), Selector: req.Selector, Ports: toCoreServicePorts(req.Ports),
		},
	}
}

func toCoreServicePorts(in []contracts.ServicePortSpec) []corev1.ServicePort {
	out := make([]corev1.ServicePort, 0, len(in))
	for _, p := range in {
		proto := corev1.ProtocolTCP
		if p.Protocol != "" {
			proto = corev1.Protocol(p.Protocol)
		}
		target := p.TargetPort
		if target == 0 {
			target = p.Port
		}
		out = append(out, corev1.ServicePort{
			Name: p.Name, Port: p.Port, TargetPort: intstr.FromInt32(target), Protocol: proto, NodePort: p.NodePort,
		})
	}
	return out
}

func (a *ClusterInfoAdapter) UpdateService(ctx context.Context, namespace, name string, req contracts.UpdateServiceRequest) (contracts.ServiceInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	var updated *corev1.Service
	err = a.call(ctx, false, func(c context.Context) error {
		svc, e := cs.CoreV1().Services(namespace).Get(c, name, metav1.GetOptions{})
		if e != nil {
			return e
		}
		applyServicePatch(svc, req)
		updated, e = cs.CoreV1().Services(namespace).Update(c, svc, metav1.UpdateOptions{})
		return e
	})
	if err != nil {
		return contracts.ServiceInfo{}, err
	}
	return toServiceInfo(*updated), nil
}

func applyServicePatch(svc *corev1.Service, req contracts.UpdateServiceRequest) {
	if req.Type != nil {
		svc.Spec.Type = corev1.ServiceType(*req.Type)
	}
	if req.Selector != nil {
		svc.Spec.Selector = req.Selector
	}
	if len(req.Ports) > 0 {
		svc.Spec.Ports = toCoreServicePorts(req.Ports)
	}
	if len(req.Labels) > 0 {
		if svc.Labels == nil {
			svc.Labels = map[string]string{}
		}
		for k, v := range req.Labels {
			svc.Labels[k] = v
		}
	}
}

func (a *ClusterInfoAdapter) DeleteService(ctx context.Context, namespace, name string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	return a.call(ctx, false, func(c context.Context) error {
		return cs.CoreV1().Services(namespace).Delete(c, name, metav1.DeleteOptions{})
	})
}

func (a *ClusterInfoAdapter) GetIngress(ctx context.Context, namespace, name string) (contracts.IngressInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.IngressInfo{}, err
	}
	var ing *networkingv1.Ingress
	err = a.call(ctx, true, func(c context.Context) (e error) {
		ing, e = cs.NetworkingV1().Ingresses(namespace).Get(c, name, metav1.GetOptions{})
		return e
	})
	if err != nil {
		return contracts.IngressInfo{}, err
	}
	return toIngressInfo(*ing), nil
}

func (a *ClusterInfoAdapter) Endpoints(ctx context.Context, namespaces []string, serviceFilter string) (contracts.ListPage[contracts.EndpointInfo], error) {
	return collectBy(ctx, a, namespaces, func(c context.Context, ns string) ([]contracts.EndpointInfo, bool, error) {
		return a.listNamespaceEndpoints(c, ns, serviceFilter)
	}, func(x, y contracts.EndpointInfo) bool { return x.Namespace+x.Name < y.Namespace+y.Name })
}

func (a *ClusterInfoAdapter) listNamespaceEndpoints(ctx context.Context, ns, serviceFilter string) ([]contracts.EndpointInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var slices *discoveryv1.EndpointSliceList
	var coreEPs *corev1.EndpointsList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		opts := metav1.ListOptions{Limit: int64(a.params.MaxItems)}
		slices, e = cs.DiscoveryV1().EndpointSlices(ns).List(c, opts)
		if e != nil {
			return e
		}
		if len(slices.Items) == 0 {
			coreEPs, e = cs.CoreV1().Endpoints(ns).List(c, opts)
		}
		return e
	})
	if err != nil {
		return nil, false, err
	}
	if len(slices.Items) > 0 {
		return mapEndpointSlices(slices.Items, serviceFilter), slices.Continue != "", nil
	}
	if coreEPs != nil {
		return mapCoreEndpoints(coreEPs.Items, serviceFilter), coreEPs.Continue != "", nil
	}
	return []contracts.EndpointInfo{}, false, nil
}

func mapEndpointSlices(items []discoveryv1.EndpointSlice, svcFilter string) []contracts.EndpointInfo {
	out := []contracts.EndpointInfo{}
	for _, s := range items {
		svc := s.Labels[contracts.LabelServiceName]
		if svcFilter != "" && svc != svcFilter && s.Name != svcFilter {
			continue
		}
		out = append(out, toEndpointInfoFromSlice(s, svc))
	}
	return out
}

func toEndpointInfoFromSlice(s discoveryv1.EndpointSlice, svc string) contracts.EndpointInfo {
	ready, notReady := []string{}, []string{}
	for _, ep := range s.Endpoints {
		isReady := ep.Conditions.Ready == nil || *ep.Conditions.Ready
		if isReady {
			ready = append(ready, ep.Addresses...)
		} else {
			notReady = append(notReady, ep.Addresses...)
		}
	}
	ports := make([]contracts.EndpointPortInfo, 0, len(s.Ports))
	for _, p := range s.Ports {
		ports = append(ports, endpointSlicePort(p))
	}
	return contracts.EndpointInfo{
		Namespace: s.Namespace, Name: s.Name, ServiceName: svc, AddressType: string(s.AddressType),
		ReadyAddresses: ready, NotReadyAddresses: notReady, Ports: ports,
	}
}

func endpointSlicePort(p discoveryv1.EndpointPort) contracts.EndpointPortInfo {
	out := contracts.EndpointPortInfo{}
	if p.Name != nil {
		out.Name = *p.Name
	}
	if p.Port != nil {
		out.Port = *p.Port
	}
	if p.Protocol != nil {
		out.Protocol = string(*p.Protocol)
	}
	return out
}

func mapCoreEndpoints(items []corev1.Endpoints, svcFilter string) []contracts.EndpointInfo {
	out := []contracts.EndpointInfo{}
	for _, ep := range items {
		if svcFilter != "" && ep.Name != svcFilter {
			continue
		}
		out = append(out, toEndpointInfoFromCore(ep))
	}
	return out
}

func toEndpointInfoFromCore(ep corev1.Endpoints) contracts.EndpointInfo {
	ready, notReady, ports := []string{}, []string{}, []contracts.EndpointPortInfo{}
	for _, sub := range ep.Subsets {
		for _, a := range sub.Addresses {
			ready = append(ready, a.IP)
		}
		for _, a := range sub.NotReadyAddresses {
			notReady = append(notReady, a.IP)
		}
		for _, p := range sub.Ports {
			ports = append(ports, contracts.EndpointPortInfo{Name: p.Name, Port: p.Port, Protocol: string(p.Protocol)})
		}
	}
	return contracts.EndpointInfo{
		Namespace: ep.Namespace, Name: ep.Name, ServiceName: ep.Name, AddressType: "IPv4",
		ReadyAddresses: ready, NotReadyAddresses: notReady, Ports: ports,
	}
}

func (a *ClusterInfoAdapter) GetClaim(ctx context.Context, namespace, name string) (contracts.ClaimInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ClaimInfo{}, err
	}
	var pvc *corev1.PersistentVolumeClaim
	var pods *corev1.PodList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		pvc, e = cs.CoreV1().PersistentVolumeClaims(namespace).Get(c, name, metav1.GetOptions{})
		if e != nil {
			return e
		}
		pods, e = cs.CoreV1().Pods(namespace).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return contracts.ClaimInfo{}, err
	}
	users := claimUsers(pods.Items)
	return toClaimInfo(*pvc, users[pvc.Name]), nil
}

func (a *ClusterInfoAdapter) DeleteClaim(ctx context.Context, namespace, name string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	return a.call(ctx, false, func(c context.Context) error {
		return cs.CoreV1().PersistentVolumeClaims(namespace).Delete(c, name, metav1.DeleteOptions{})
	})
}

func sortedStringKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
