/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLOUT OWNED VIRTUAL SERVICE

  - Writes only virtual services it created (managed-by label), in namespaces labelled for the tenant.
  - A weighted subset must be declared by a destination rule and have a ready pod before it gets traffic.
*/
package adapters

import (
	"context"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const managedByLabel = "app.kubernetes.io/managed-by"

var (
	destinationRuleGVR = schema.GroupVersionResource{Group: "networking.istio.io", Version: "v1alpha3", Resource: "destinationrules"}
	namespaceGVR       = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
	podGVR             = schema.GroupVersionResource{Version: "v1", Resource: "pods"}
)

func (a *MeshTrafficAdapter) SetGuard(guard contracts.MeshGuard) {
	a.guard = guard
}

func (a *MeshTrafficAdapter) guarded(ctx context.Context, op string, target ports.RolloutTarget, fn func(context.Context) error) error {
	errKind := ""
	return instrument.ClientSpan(ctx, "deployment_strategies.adapter.mesh."+op, func(spanCtx context.Context) error {
		if err := a.preflight(&errKind, errors.NewDownstreamUnavailableError("mesh traffic adapter disabled: fail-closed")); err != nil {
			return err
		}
		return instrument.FromExternal(a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanMeshAttempt, func(opCtx context.Context) error {
			if err := a.checkNamespace(opCtx, target); err != nil {
				return err
			}
			return fn(opCtx)
		})))
	}, attribute.String("integration.id", meshIntegrationID), attribute.String("tenant.id", target.TenantID))
}

func (a *MeshTrafficAdapter) checkNamespace(ctx context.Context, target ports.RolloutTarget) error {
	ns, err := a.dynClient.Resource(namespaceGVR).Get(ctx, target.Namespace, metav1.GetOptions{})
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return mapped
	}
	// WHY: the orchestrator stamps the shared workload label; the configured key wins when present.
	owner, labelled := ns.GetLabels()[a.guard.TenantLabelKey]
	if !labelled {
		owner = ns.GetLabels()[kernel.WorkloadTenantLabelKey]
	}
	if a.guard.TenantLabelKey == "" || owner != target.TenantID || slices.Contains(a.guard.Protected, target.Namespace) {
		return instrument.FromExternal(errors.NewNotFoundError("namespace not found"))
	}
	return nil
}

func (a *MeshTrafficAdapter) SetDestinationWeights(ctx context.Context, target ports.RolloutTarget, destinations []contracts.WeightedDestination) error {
	return a.guarded(ctx, "set_destination_weights", target, func(ctx context.Context) error {
		if err := a.checkSubsets(ctx, target, destinations); err != nil {
			return err
		}
		return a.writeVirtualService(ctx, target, destinations)
	})
}

func (a *MeshTrafficAdapter) declaredSubsets(ctx context.Context, target ports.RolloutTarget) (map[string]map[string]string, error) {
	list, err := a.dynClient.Resource(destinationRuleGVR).Namespace(target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return nil, mapped
	}
	hosts := []string{target.WorkloadID, target.WorkloadID + "." + target.Namespace, target.WorkloadID + "." + target.Namespace + ".svc." + a.guard.ClusterDomain}
	out := map[string]map[string]string{}
	for _, rule := range list.Items {
		if host, _, _ := unstructured.NestedString(rule.Object, "spec", "host"); !slices.Contains(hosts, host) {
			continue
		}
		subsets, _, _ := unstructured.NestedSlice(rule.Object, "spec", "subsets")
		for _, raw := range subsets {
			if subset, ok := raw.(map[string]interface{}); ok {
				name, _, _ := unstructured.NestedString(subset, "name")
				out[name], _, _ = unstructured.NestedStringMap(subset, "labels")
			}
		}
	}
	return out, nil
}

func (a *MeshTrafficAdapter) checkSubsets(ctx context.Context, target ports.RolloutTarget, destinations []contracts.WeightedDestination) error {
	declared, err := a.declaredSubsets(ctx, target)
	if err != nil {
		return err
	}
	for _, d := range destinations {
		selector, ok := declared[d.Subset]
		if !ok || len(selector) == 0 {
			return instrument.FromExternal(errors.NewRuleViolationError(contracts.RuleIDDestinations, "no destination rule declares subset "+d.Subset+" for this workload"))
		}
		if d.Weight == 0 {
			continue
		}
		if err := a.requireReadyPod(ctx, target.Namespace, labels.SelectorFromSet(selector).String(), d.Subset); err != nil {
			return err
		}
	}
	return nil
}

func (a *MeshTrafficAdapter) requireReadyPod(ctx context.Context, namespace, selector, subset string) error {
	pods, err := a.dynClient.Resource(podGVR).Namespace(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return mapped
	}
	for _, pod := range pods.Items {
		conditions, _, _ := unstructured.NestedSlice(pod.Object, "status", "conditions")
		for _, raw := range conditions {
			if c, ok := raw.(map[string]interface{}); ok && c["type"] == "Ready" && c["status"] == "True" {
				return nil
			}
		}
	}
	return instrument.FromExternal(errors.NewRuleViolationError(contracts.RuleIDDestinations, "subset "+subset+" has no ready pod"))
}

func httpRoutes(host string, destinations []contracts.WeightedDestination) []interface{} {
	route := make([]interface{}, 0, len(destinations))
	for _, d := range destinations {
		route = append(route, map[string]interface{}{
			"destination": map[string]interface{}{"host": host, "subset": d.Subset},
			"weight":      int64(d.Weight),
		})
	}
	return []interface{}{map[string]interface{}{"route": route}}
}

func (a *MeshTrafficAdapter) writeVirtualService(ctx context.Context, target ports.RolloutTarget, destinations []contracts.WeightedDestination) error {
	client := a.dynClient.Resource(virtualServiceGVR).Namespace(target.Namespace)
	existing, err := client.Get(ctx, target.WorkloadID, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		_, err = client.Create(ctx, newVirtualService(target, destinations), metav1.CreateOptions{FieldManager: meshFieldManager})
	} else if err == nil {
		if existing.GetLabels()[managedByLabel] != meshFieldManager {
			return instrument.FromExternal(errors.NewConflictError("virtual service is managed elsewhere and is not changed by rollouts"))
		}
		if err := unstructured.SetNestedSlice(existing.Object, httpRoutes(target.WorkloadID, destinations), "spec", "http"); err != nil {
			return instrument.FromExternal(err)
		}
		_, err = client.Update(ctx, existing, metav1.UpdateOptions{FieldManager: meshFieldManager})
	}
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return mapped
	}
	return nil
}

func newVirtualService(target ports.RolloutTarget, destinations []contracts.WeightedDestination) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": virtualServiceGVR.Group + "/" + virtualServiceGVR.Version,
		"kind":       "VirtualService",
		"metadata": map[string]interface{}{
			"name": target.WorkloadID, "namespace": target.Namespace,
			"labels": map[string]interface{}{managedByLabel: meshFieldManager},
		},
		"spec": map[string]interface{}{
			"hosts": []interface{}{target.WorkloadID},
			"http":  httpRoutes(target.WorkloadID, destinations),
		},
	}}
}

func (a *MeshTrafficAdapter) GetDestinationWeights(ctx context.Context, target ports.RolloutTarget) ([]contracts.WeightedDestination, error) {
	var out []contracts.WeightedDestination
	err := a.guarded(ctx, "get_destination_weights", target, func(ctx context.Context) error {
		vs, err := a.dynClient.Resource(virtualServiceGVR).Namespace(target.Namespace).Get(ctx, target.WorkloadID, metav1.GetOptions{})
		if k8serrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			mapped, _ := mapK8sTrafficError(err)
			return mapped
		}
		out = readDestinations(vs.Object)
		return nil
	})
	return out, err
}

func readDestinations(obj map[string]interface{}) []contracts.WeightedDestination {
	var out []contracts.WeightedDestination
	routes, _, _ := unstructured.NestedSlice(obj, "spec", "http")
	if len(routes) == 0 {
		return out
	}
	first, _ := routes[0].(map[string]interface{})
	destinations, _, _ := unstructured.NestedSlice(first, "route")
	for _, raw := range destinations {
		if d, ok := raw.(map[string]interface{}); ok {
			subset, _, _ := unstructured.NestedString(d, "destination", "subset")
			weight, _ := parseNumericWeight(d["weight"])
			out = append(out, contracts.WeightedDestination{Subset: subset, Weight: weight})
		}
	}
	return out
}
