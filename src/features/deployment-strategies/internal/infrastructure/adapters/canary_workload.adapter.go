/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CANARY WORKLOAD ADAPTER (V.3 role 11)

  - Owns <service>-canary and the DestinationRule <service>; the stable Deployment belongs to the tenant.
  - Readiness waits end when the caller's context or the Deployment's own progress deadline ends.
*/
package adapters

import (
	"context"
	"encoding/json"

	"go.opentelemetry.io/otel/attribute"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const (
	canarySuffix               = "-canary"
	appNameLabel               = "app.kubernetes.io/name"
	sidecarContainerName       = "istio-proxy"
	reasonProgressDeadline     = "ProgressDeadlineExceeded"
	metadataNameFieldSelector  = "metadata.name="
	canaryIntegrationOperation = "deployment_strategies.adapter.canary."
)

type CanaryWorkloadAdapter struct {
	kube kubernetes.Interface
	dyn  dynamic.Interface
}

func NewCanaryWorkloadAdapter(kube kubernetes.Interface, dyn dynamic.Interface) *CanaryWorkloadAdapter {
	return &CanaryWorkloadAdapter{kube: kube, dyn: dyn}
}

func (a *CanaryWorkloadAdapter) span(ctx context.Context, op, namespace, workload string, fn func(context.Context) error) error {
	return instrument.ClientSpan(ctx, canaryIntegrationOperation+op, func(ctx context.Context) error {
		return instrument.FromExternal(fn(ctx))
	}, attribute.String("k8s.namespace", namespace), attribute.String("workload.id", workload))
}

func (a *CanaryWorkloadAdapter) EnsureCanary(ctx context.Context, target ports.RolloutTarget, image string, replicas int, manifest string) error {
	return a.span(ctx, "ensure", target.Namespace, target.WorkloadID, func(ctx context.Context) error {
		if replicas <= 0 {
			return errors.NewRuleViolationError(contracts.RuleIDDestinations, "rollout plan declares no canary replicas")
		}
		stable, err := a.ownedStable(ctx, target)
		if err != nil {
			return err
		}
		template, err := canaryTemplate(stable, image, manifest)
		if err != nil {
			return err
		}
		if err := a.update(ctx, target.Namespace, target.WorkloadID, func(dep *appsv1.Deployment) error {
			setSubsetLabels(&dep.Spec.Template, contracts.SubsetStable)
			return nil
		}); err != nil {
			return err
		}
		if err := a.applyCanary(ctx, target, template, int32(replicas)); err != nil {
			return err
		}
		if err := a.applyDestinationRule(ctx, target); err != nil {
			return err
		}
		if err := a.awaitReady(ctx, target.Namespace, target.WorkloadID); err != nil {
			return err
		}
		return a.awaitReady(ctx, target.Namespace, target.WorkloadID+canarySuffix)
	})
}

func (a *CanaryWorkloadAdapter) ownedStable(ctx context.Context, target ports.RolloutTarget) (*appsv1.Deployment, error) {
	dep, err := a.kube.AppsV1().Deployments(target.Namespace).Get(ctx, target.WorkloadID, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return nil, errors.NewNotFoundError("no stable deployment " + target.WorkloadID + " in namespace " + target.Namespace + "; deploy the service first")
	}
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return nil, mapped
	}
	if dep.Labels[kernel.WorkloadTenantLabelKey] != target.TenantID {
		return nil, errors.NewNotFoundError("deployment not found")
	}
	if dep.Spec.Replicas != nil && *dep.Spec.Replicas == 0 {
		return nil, errors.NewRuleViolationError(contracts.RuleIDDestinations, "stable deployment has no replicas")
	}
	return dep, nil
}

func canaryTemplate(stable *appsv1.Deployment, image, manifest string) (corev1.PodTemplateSpec, error) {
	if manifest != "" {
		var desired appsv1.Deployment
		if err := json.Unmarshal([]byte(manifest), &desired); err != nil {
			return corev1.PodTemplateSpec{}, errors.NewInternalError("unreadable deployment manifest: " + err.Error())
		}
		return desired.Spec.Template, nil
	}
	template := *stable.Spec.Template.DeepCopy()
	if len(template.Spec.Containers) == 0 {
		return template, errors.NewRuleViolationError(contracts.RuleIDDestinations, "stable deployment has no containers")
	}
	template.Spec.Containers[0].Image = image
	return template, nil
}

func setSubsetLabels(template *corev1.PodTemplateSpec, subset string) {
	if template.Labels == nil {
		template.Labels = map[string]string{}
	}
	template.Labels[kernel.WorkloadVersionLabelKey] = subset
	template.Labels[kernel.MeshInjectLabelKey] = "true"
}

func (a *CanaryWorkloadAdapter) update(ctx context.Context, namespace, name string, mutate func(*appsv1.Deployment) error) error {
	client := a.kube.AppsV1().Deployments(namespace)
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		dep, err := client.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if err := mutate(dep); err != nil {
			return err
		}
		_, err = client.Update(ctx, dep, metav1.UpdateOptions{FieldManager: meshFieldManager})
		return err
	})
	if _, refused := errors.AsApplicationError(err); err == nil || refused {
		return err
	}
	mapped, _ := mapK8sTrafficError(err)
	return mapped
}

func (a *CanaryWorkloadAdapter) applyCanary(ctx context.Context, target ports.RolloutTarget, template corev1.PodTemplateSpec, replicas int32) error {
	setSubsetLabels(&template, contracts.SubsetCanary)
	template.Labels[appNameLabel] = target.WorkloadID
	name := target.WorkloadID + canarySuffix
	selector := map[string]string{appNameLabel: target.WorkloadID, kernel.WorkloadVersionLabelKey: contracts.SubsetCanary}
	desired := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: target.Namespace, Labels: map[string]string{
			appNameLabel: target.WorkloadID, managedByLabel: meshFieldManager, kernel.WorkloadTenantLabelKey: target.TenantID,
		}},
		Spec: appsv1.DeploymentSpec{Replicas: &replicas, Selector: &metav1.LabelSelector{MatchLabels: selector}, Template: template},
	}
	_, err := a.kube.AppsV1().Deployments(target.Namespace).Create(ctx, desired, metav1.CreateOptions{FieldManager: meshFieldManager})
	if k8serrors.IsAlreadyExists(err) {
		return a.update(ctx, target.Namespace, name, func(existing *appsv1.Deployment) error {
			if existing.Labels[managedByLabel] != meshFieldManager || existing.Labels[kernel.WorkloadTenantLabelKey] != target.TenantID {
				return errors.NewConflictError("deployment " + name + " is managed elsewhere")
			}
			existing.Spec.Replicas, existing.Spec.Template = &replicas, template
			return nil
		})
	}
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return mapped
	}
	return nil
}

func (a *CanaryWorkloadAdapter) applyDestinationRule(ctx context.Context, target ports.RolloutTarget) error {
	subset := func(name string) interface{} {
		return map[string]interface{}{"name": name, "labels": map[string]interface{}{kernel.WorkloadVersionLabelKey: name}}
	}
	spec := map[string]interface{}{"host": target.WorkloadID, "subsets": []interface{}{subset(contracts.SubsetStable), subset(contracts.SubsetCanary)}}
	client := a.dyn.Resource(destinationRuleGVR).Namespace(target.Namespace)
	existing, err := client.Get(ctx, target.WorkloadID, metav1.GetOptions{})
	switch {
	case k8serrors.IsNotFound(err):
		_, err = client.Create(ctx, &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": destinationRuleGVR.Group + "/" + destinationRuleGVR.Version,
			"kind":       "DestinationRule",
			"metadata": map[string]interface{}{"name": target.WorkloadID, "namespace": target.Namespace,
				"labels": map[string]interface{}{managedByLabel: meshFieldManager}},
			"spec": spec,
		}}, metav1.CreateOptions{FieldManager: meshFieldManager})
	case err == nil:
		if existing.GetLabels()[managedByLabel] != meshFieldManager {
			return errors.NewConflictError("destination rule " + target.WorkloadID + " is managed elsewhere")
		}
		existing.Object["spec"] = spec
		_, err = client.Update(ctx, existing, metav1.UpdateOptions{FieldManager: meshFieldManager})
	}
	if err != nil {
		mapped, _ := mapK8sTrafficError(err)
		return mapped
	}
	return nil
}

func rolledOut(dep *appsv1.Deployment) bool {
	want := int32(1)
	if dep.Spec.Replicas != nil {
		want = *dep.Spec.Replicas
	}
	s := dep.Status
	return s.ObservedGeneration >= dep.Generation && s.UpdatedReplicas == want && s.Replicas == want && s.AvailableReplicas == want
}

func stalled(dep *appsv1.Deployment) bool {
	if dep.Status.ObservedGeneration < dep.Generation {
		return false
	}
	for _, c := range dep.Status.Conditions {
		if c.Type == appsv1.DeploymentProgressing && c.Reason == reasonProgressDeadline {
			return true
		}
	}
	return false
}

func (a *CanaryWorkloadAdapter) awaitReady(ctx context.Context, namespace, name string) error {
	for {
		w, err := a.kube.AppsV1().Deployments(namespace).Watch(ctx, metav1.ListOptions{FieldSelector: metadataNameFieldSelector + name})
		if err != nil {
			mapped, _ := mapK8sTrafficError(err)
			return mapped
		}
		done, err := followRollout(ctx, w, name)
		w.Stop()
		if done || err != nil {
			return err
		}
	}
}

// followRollout returns done=false with no error when the API server closed the watch.
func followRollout(ctx context.Context, w watch.Interface, name string) (bool, error) {
	for {
		select {
		case <-ctx.Done():
			return false, errors.NewDownstreamUnavailableError("timed out waiting for deployment " + name + " to become ready")
		case event, open := <-w.ResultChan():
			if !open {
				return false, nil
			}
			if event.Type == watch.Deleted || event.Type == watch.Error {
				return false, errors.NewDownstreamUnavailableError("lost deployment " + name + " while waiting for it")
			}
			dep, ok := event.Object.(*appsv1.Deployment)
			if !ok {
				continue
			}
			if rolledOut(dep) {
				return true, nil
			}
			if stalled(dep) {
				return false, errors.NewDownstreamUnavailableError("deployment " + name + " did not become ready before its progress deadline")
			}
		}
	}
}

func (a *CanaryWorkloadAdapter) GetCanaryHealth(ctx context.Context, namespace, workloadID string) (contracts.PodHealthReport, error) {
	var report contracts.PodHealthReport
	err := a.span(ctx, "health", namespace, workloadID, func(ctx context.Context) error {
		dep, err := a.kube.AppsV1().Deployments(namespace).Get(ctx, workloadID+canarySuffix, metav1.GetOptions{})
		if err != nil {
			mapped, _ := mapK8sTrafficError(err)
			return mapped
		}
		pods, err := a.kube.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: metav1.FormatLabelSelector(dep.Spec.Selector)})
		if err != nil {
			mapped, _ := mapK8sTrafficError(err)
			return mapped
		}
		desired := 0
		if dep.Spec.Replicas != nil {
			desired = int(*dep.Spec.Replicas)
		}
		report = aggregatePodHealth(desired, withSidecarStatuses(pods.Items))
		return nil
	})
	return report, err
}

// Native sidecars report under init container statuses.
func withSidecarStatuses(pods []corev1.Pod) []corev1.Pod {
	for i := range pods {
		for _, status := range pods[i].Status.InitContainerStatuses {
			if status.Name == sidecarContainerName {
				pods[i].Status.ContainerStatuses = append(pods[i].Status.ContainerStatuses, status)
			}
		}
	}
	return pods
}

func (a *CanaryWorkloadAdapter) ScaleCanaryReplicas(ctx context.Context, namespace, workloadID string, replicas int) error {
	return a.span(ctx, "scale", namespace, workloadID, func(ctx context.Context) error {
		return a.update(ctx, namespace, workloadID+canarySuffix, func(dep *appsv1.Deployment) error {
			if dep.Labels[managedByLabel] != meshFieldManager {
				return errors.NewConflictError("canary deployment is managed elsewhere")
			}
			n := int32(replicas)
			dep.Spec.Replicas = &n
			return nil
		})
	})
}

// PromoteStableRevision copies the canary pod template onto the stable Deployment and waits for it.
func (a *CanaryWorkloadAdapter) PromoteStableRevision(ctx context.Context, namespace, workloadID, _ string) error {
	return a.span(ctx, "promote", namespace, workloadID, func(ctx context.Context) error {
		canary, err := a.kube.AppsV1().Deployments(namespace).Get(ctx, workloadID+canarySuffix, metav1.GetOptions{})
		if err != nil {
			mapped, _ := mapK8sTrafficError(err)
			return mapped
		}
		template := *canary.Spec.Template.DeepCopy()
		setSubsetLabels(&template, contracts.SubsetStable)
		if err := a.update(ctx, namespace, workloadID, func(stable *appsv1.Deployment) error {
			stable.Spec.Template = template
			if stable.Annotations == nil {
				stable.Annotations = map[string]string{}
			}
			for key, value := range template.Annotations {
				stable.Annotations[key] = value
			}
			return nil
		}); err != nil {
			return err
		}
		return a.awaitReady(ctx, namespace, workloadID)
	})
}
