/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES AUTOSCALER AND WORKLOAD HARDENING ADAPTER (V.3 role 11)

 1. Role:
    - Creates, updates and compensates the HorizontalPodAutoscaler of a deployed service.
    - Applies the configured resource requests and security context to the rendered workload.
 2. Invariants:
    - An autoscaler of another tenant is never changed or deleted.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *LiveKubernetesRolloutAdapter) WithWorkloadSettings(settings contracts.WorkloadSettings) *LiveKubernetesRolloutAdapter {
	a.settings = settings
	return a
}

// ponytail: non-root and capability drop apply to direct deploys only; application images often need root.
func applyWorkloadSettings(spec *appsv1.DeploymentSpec, req contracts.DeployRequest, settings contracts.WorkloadSettings) {
	c := &spec.Template.Spec.Containers[0]
	if len(c.Resources.Requests) == 0 {
		c.Resources.Requests = resourceList(settings.CPURequest, settings.MemoryRequest)
	}
	if len(c.Resources.Limits) == 0 {
		c.Resources.Limits = resourceList(settings.CPULimit, settings.MemoryLimit)
	}
	if req.Runtime != nil {
		return
	}
	if settings.RunAsNonRoot {
		nonRoot := true
		c.SecurityContext.RunAsNonRoot = &nonRoot
	}
	if settings.DropAllCapabilities {
		c.SecurityContext.Capabilities = &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}
	}
}

func resourceList(cpu, memory string) corev1.ResourceList {
	list := corev1.ResourceList{}
	for name, value := range map[corev1.ResourceName]string{corev1.ResourceCPU: cpu, corev1.ResourceMemory: memory} {
		if q, err := resource.ParseQuantity(value); err == nil {
			list[name] = q
		}
	}
	if len(list) == 0 {
		return nil
	}
	return list
}

func (a *LiveKubernetesRolloutAdapter) ApplyAutoscaler(ctx context.Context, req contracts.DeployRequest, spec contracts.AutoscalerSpec) error {
	if a.client == nil {
		return sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
	}
	return a.attempt(ctx, "k8s.rollout apply_autoscaler", func(opCtx context.Context) error {
		hpas := a.client.Clientset().AutoscalingV2().HorizontalPodAutoscalers(req.Namespace)
		want := buildAutoscaler(req, spec)
		existing, err := hpas.Get(opCtx, req.ServiceName, metav1.GetOptions{})
		if k8serrors.IsNotFound(err) {
			want.Annotations = withCreatorRun(map[string]string{}, req.RunID)
			_, err = hpas.Create(opCtx, want, metav1.CreateOptions{})
			return err
		}
		if err != nil {
			return err
		}
		if err := checkTenantOwner(existing.Labels, req.TenantID, "autoscaler"); err != nil {
			return err
		}
		want.Annotations, want.ResourceVersion = existing.Annotations, existing.ResourceVersion
		_, err = hpas.Update(opCtx, want, metav1.UpdateOptions{})
		return err
	})
}

func buildAutoscaler(req contracts.DeployRequest, spec contracts.AutoscalerSpec) *autoscalingv2.HorizontalPodAutoscaler {
	return &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: req.ServiceName, Namespace: req.Namespace, Labels: buildWorkloadLabels(req)},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{APIVersion: "apps/v1", Kind: "Deployment", Name: req.ServiceName},
			MinReplicas:    &spec.MinReplicas,
			MaxReplicas:    spec.MaxReplicas,
			Metrics: []autoscalingv2.MetricSpec{{Type: autoscalingv2.ResourceMetricSourceType, Resource: &autoscalingv2.ResourceMetricSource{
				Name:   corev1.ResourceCPU,
				Target: autoscalingv2.MetricTarget{Type: autoscalingv2.UtilizationMetricType, AverageUtilization: &spec.TargetCPUPercent},
			}}},
		},
	}
}

func deleteOwnedAutoscaler(ctx context.Context, cs kubernetes.Interface, req contracts.DeployRequest) error {
	hpas := cs.AutoscalingV2().HorizontalPodAutoscalers(req.Namespace)
	existing, err := hpas.Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !createdByRun(existing.Annotations, req.RunID) || !isOwnedWorkloadLabels(existing.Labels, req.TenantID) {
		return nil
	}
	if err := hpas.Delete(ctx, req.ServiceName, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (a *LiveKubernetesRolloutAdapter) WorkloadExists(ctx context.Context, req contracts.DeployRequest) (exists bool, err error) {
	if a.client == nil {
		return false, sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
	}
	err = a.attempt(ctx, "k8s.rollout workload_exists", func(opCtx context.Context) error {
		_, getErr := a.client.Clientset().AppsV1().Deployments(req.Namespace).Get(opCtx, req.ServiceName, metav1.GetOptions{})
		if k8serrors.IsNotFound(getErr) {
			return nil
		}
		exists = getErr == nil
		return getErr
	})
	return exists, err
}
