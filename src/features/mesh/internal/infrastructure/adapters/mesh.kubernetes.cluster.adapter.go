/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh KUBERNETES CLUSTER ADAPTER

  - Lists are bounded by max items and report truncation; every call runs under the resilience executor.
  - A cluster without the Istio CRDs returns no Istio objects. The one write is a label merge patch.
*/
package adapters

import (
	"context"
	"encoding/json"
	"time"

	"go.opentelemetry.io/otel/attribute"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

var _ ports.MeshClusterPort = (*KubernetesClusterAdapter)(nil)

type ClusterOptions struct {
	ProxyContainer string
	Limits         ports.MeshLimitsPort
}

type maxItemsKey struct{}

type KubernetesClusterAdapter struct {
	client   kubernetes.Interface
	dynamic  dynamic.Interface
	executor *resilience.ResilienceExecutor
	opts     ClusterOptions
}

func NewKubernetesClusterAdapter(client kubernetes.Interface, dyn dynamic.Interface, cfg resilience.ResilienceConfig, opts ClusterOptions) *KubernetesClusterAdapter {
	return &KubernetesClusterAdapter{client: client, dynamic: dyn, executor: resilience.NewResilienceExecutor(cfg), opts: opts}
}

func (a *KubernetesClusterAdapter) call(ctx context.Context, operation string, op func(context.Context) error) error {
	if a.client == nil || a.dynamic == nil {
		return instrument.FromExternal(kernel.NewPortError(kernel.PortErrorUnavailable, "kubernetes is not configured", nil))
	}
	limits, err := a.opts.Limits.Limits(ctx)
	if err != nil {
		return err
	}
	return instrument.ClientSpan(ctx, contracts.SpanKubernetes+operation, func(ctx context.Context) error {
		return a.executor.Execute(ctx, true, func(opCtx context.Context) error {
			bounded, cancel := context.WithTimeout(context.WithValue(opCtx, maxItemsKey{}, limits.MaxItems), time.Duration(limits.RequestTimeoutSeconds)*time.Second)
			defer cancel()
			return toPortError(op(bounded))
		})
	}, attribute.String(contracts.AttrPeerService, contracts.IntegrationKubernetes))
}

func toPortError(err error) error {
	if err == nil {
		return nil
	}
	kind := kernel.PortErrorUnavailable
	switch {
	case k8serrors.IsNotFound(err):
		kind = kernel.PortErrorNotFound
	case k8serrors.IsConflict(err):
		kind = kernel.PortErrorConflict
	case k8serrors.IsTooManyRequests(err):
		kind = kernel.PortErrorThrottled
	case k8serrors.IsForbidden(err), k8serrors.IsUnauthorized(err):
		kind = kernel.PortErrorCredential
	case k8serrors.IsInvalid(err), k8serrors.IsBadRequest(err):
		kind = kernel.PortErrorInvalid
	}
	return instrument.FromExternal(kernel.NewPortError(kind, "kubernetes API request failed", err))
}

func listOptions(ctx context.Context, selector string) metav1.ListOptions {
	limit, _ := ctx.Value(maxItemsKey{}).(int)
	return metav1.ListOptions{LabelSelector: selector, Limit: int64(limit)}
}

func (a *KubernetesClusterAdapter) Deployments(ctx context.Context, namespace, selector string) ([]ports.ClusterDeployment, error) {
	var out []ports.ClusterDeployment
	err := a.call(ctx, "list_deployments", func(ctx context.Context) error {
		list, err := a.client.AppsV1().Deployments(namespace).List(ctx, listOptions(ctx, selector))
		if err != nil {
			return err
		}
		out = make([]ports.ClusterDeployment, 0, len(list.Items))
		for _, d := range list.Items {
			image := ""
			if len(d.Spec.Template.Spec.Containers) > 0 {
				image = d.Spec.Template.Spec.Containers[0].Image
			}
			out = append(out, ports.ClusterDeployment{Name: d.Name, Image: image, Replicas: d.Status.Replicas, Ready: d.Status.ReadyReplicas})
		}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) Namespaces(ctx context.Context) (ports.ListResult[ports.ClusterNamespace], error) {
	var out ports.ListResult[ports.ClusterNamespace]
	err := a.call(ctx, "list_namespaces", func(ctx context.Context) error {
		list, err := a.client.CoreV1().Namespaces().List(ctx, listOptions(ctx, ""))
		if err != nil {
			return err
		}
		out = ports.ListResult[ports.ClusterNamespace]{Truncated: list.Continue != ""}
		for _, ns := range list.Items {
			out.Items = append(out.Items, ports.ClusterNamespace{Name: ns.Name, Labels: ns.Labels})
		}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) Namespace(ctx context.Context, name string) (ports.ClusterNamespace, error) {
	var out ports.ClusterNamespace
	err := a.call(ctx, "get_namespace", func(ctx context.Context) error {
		ns, err := a.client.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		out = ports.ClusterNamespace{Name: ns.Name, Labels: ns.Labels}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) Pods(ctx context.Context, namespace string) (ports.ListResult[ports.ClusterPod], error) {
	var out ports.ListResult[ports.ClusterPod]
	err := a.call(ctx, "list_pods", func(ctx context.Context) error {
		list, err := a.client.CoreV1().Pods(namespace).List(ctx, listOptions(ctx, ""))
		if err != nil {
			return err
		}
		out = ports.ListResult[ports.ClusterPod]{Truncated: list.Continue != ""}
		for i := range list.Items {
			if phase := list.Items[i].Status.Phase; phase != corev1.PodSucceeded && phase != corev1.PodFailed {
				out.Items = append(out.Items, a.toPod(&list.Items[i]))
			}
		}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) toPod(p *corev1.Pod) ports.ClusterPod {
	out := ports.ClusterPod{Namespace: p.Namespace, Name: p.Name, Labels: p.Labels, OwnerKind: contracts.OwnerPod, OwnerName: p.Name}
	if owner := metav1.GetControllerOf(p); owner != nil {
		out.OwnerKind, out.OwnerName = owner.Kind, owner.Name
	}
	for _, condition := range p.Status.Conditions {
		if condition.Type == corev1.PodReady {
			out.Ready = condition.Status == corev1.ConditionTrue
		}
	}
	for _, c := range append(append([]corev1.Container{}, p.Spec.Containers...), p.Spec.InitContainers...) {
		if c.Name == a.opts.ProxyContainer {
			out.Sidecar = c.Image
		}
	}
	return out
}

func (a *KubernetesClusterAdapter) Services(ctx context.Context, namespace string) (ports.ListResult[ports.ClusterService], error) {
	var out ports.ListResult[ports.ClusterService]
	err := a.call(ctx, "list_services", func(ctx context.Context) error {
		list, err := a.client.CoreV1().Services(namespace).List(ctx, listOptions(ctx, ""))
		if err != nil {
			return err
		}
		out = ports.ListResult[ports.ClusterService]{Truncated: list.Continue != ""}
		for i := range list.Items {
			out.Items = append(out.Items, toService(&list.Items[i]))
		}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) Service(ctx context.Context, namespace, name string) (ports.ClusterService, error) {
	var out ports.ClusterService
	err := a.call(ctx, "get_service", func(ctx context.Context) error {
		svc, err := a.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		out = toService(svc)
		return nil
	})
	return out, err
}

func toService(s *corev1.Service) ports.ClusterService {
	out := ports.ClusterService{
		Namespace: s.Namespace, Name: s.Name, Type: string(s.Spec.Type), ClusterIP: s.Spec.ClusterIP,
		ResourceVersion: s.ResourceVersion, Selector: s.Spec.Selector,
	}
	for _, p := range s.Spec.Ports {
		out.Ports = append(out.Ports, ports.ClusterPort{Name: p.Name, Port: p.Port, Protocol: string(p.Protocol), TargetPort: p.TargetPort.String()})
	}
	return out
}

func (a *KubernetesClusterAdapter) Endpoints(ctx context.Context, namespace, service string) ([]ports.ClusterEndpoint, error) {
	var out []ports.ClusterEndpoint
	err := a.call(ctx, "list_endpoints", func(ctx context.Context) error {
		list, err := a.client.DiscoveryV1().EndpointSlices(namespace).List(ctx, listOptions(ctx, discoveryv1.LabelServiceName+"="+service))
		if err != nil {
			return err
		}
		out = nil
		for _, slice := range list.Items {
			out = append(out, toEndpoints(slice.Endpoints)...)
		}
		return nil
	})
	return out, err
}

func toEndpoints(endpoints []discoveryv1.Endpoint) []ports.ClusterEndpoint {
	var out []ports.ClusterEndpoint
	for _, e := range endpoints {
		ready := e.Conditions.Ready == nil || *e.Conditions.Ready
		item := ports.ClusterEndpoint{Ready: ready}
		if e.TargetRef != nil {
			item.Pod = e.TargetRef.Name
		}
		if e.NodeName != nil {
			item.Node = *e.NodeName
		}
		for _, address := range e.Addresses {
			item.Address = address
			out = append(out, item)
		}
	}
	return out
}

func (a *KubernetesClusterAdapter) IstioObjects(ctx context.Context, resource, namespace string) ([]ports.ClusterObject, error) {
	var out []ports.ClusterObject
	gvr := schema.GroupVersionResource{Group: contracts.IstioGroup, Version: contracts.IstioVersion, Resource: resource}
	err := a.call(ctx, "list_istio_objects", func(ctx context.Context) error {
		list, err := a.dynamic.Resource(gvr).Namespace(namespace).List(ctx, listOptions(ctx, ""))
		if k8serrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		out = nil
		for _, item := range list.Items {
			spec, _ := item.Object["spec"].(map[string]any)
			out = append(out, ports.ClusterObject{Namespace: item.GetNamespace(), Name: item.GetName(), Spec: spec})
		}
		return nil
	})
	return out, err
}

func (a *KubernetesClusterAdapter) LabelNamespace(ctx context.Context, name string, labels map[string]*string) error {
	applied := map[string]string{}
	for key, value := range labels {
		if value != nil {
			applied[key] = *value
		}
	}
	patch, err := json.Marshal(map[string]any{
		"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": name, "labels": applied},
	})
	if err != nil {
		return instrument.FromExternal(kernel.NewPortError(kernel.PortErrorInternal, "label patch could not be encoded", err))
	}
	return a.call(ctx, "apply_namespace_labels", func(ctx context.Context) error {
		_, err := a.client.CoreV1().Namespaces().Patch(ctx, name, types.ApplyPatchType, patch, metav1.PatchOptions{FieldManager: contracts.FieldManager})
		return err
	})
}
