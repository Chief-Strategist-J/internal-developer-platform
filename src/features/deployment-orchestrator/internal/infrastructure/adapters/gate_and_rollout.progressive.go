/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROGRESSIVE DELIVERY HAND-OFF (V.3 role 11)

 1. Role:
    - A deploy that names a rollout plan never rolls the running Deployment; the rollout engine does.
    - A first release has no stable version to compare with, and a rollback returns to one at once.
 2. Invariants:
    - An update restamps the run annotations and keeps the labels an earlier traffic split selects on.
    - No rollout engine means an explicit failure; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"

	appsv1 "k8s.io/api/apps/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func (a *LiveKubernetesRolloutAdapter) SetProgressiveRollout(fn ProgressiveRolloutFunc, stop StopRolloutFunc) {
	a.stopRollout = stop
	a.progressive = fn
}

func (a *LiveKubernetesRolloutAdapter) startProgressive(ctx context.Context, req contracts.DeployRequest, desired *appsv1.Deployment) (bool, error) {
	if req.RolledBackFromRunID != "" {
		if a.stopRollout == nil {
			return false, nil
		}
		return false, a.stopRollout(ctx, req.TenantID, req.Namespace, req.ServiceName, req.RollbackReason)
	}
	if req.StrategyID == "" {
		return false, nil
	}
	existing, err := a.client.Clientset().AppsV1().Deployments(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := checkTenantOwner(existing.Labels, req.TenantID, "deployment"); err != nil {
		return false, err
	}
	if a.progressive == nil {
		return false, sharedErrors.NewDownstreamUnavailableError("rollout engine unavailable: fail-closed")
	}
	raw, err := json.Marshal(desired)
	if err != nil {
		return false, err
	}
	return true, a.progressive(ctx, req, desired.Spec.Template.Spec.Containers[0].Image, string(raw))
}

func updateGuard(req contracts.DeployRequest, desired *appsv1.Deployment) func(*appsv1.Deployment) error {
	return func(existing *appsv1.Deployment) error {
		if err := tenantOwnerGuard(req.TenantID)(existing); err != nil {
			return err
		}
		for _, key := range []string{kernel.WorkloadVersionLabelKey, kernel.MeshInjectLabelKey} {
			if value, ok := existing.Spec.Template.Labels[key]; ok {
				labels := map[string]string{key: value}
				for k, v := range desired.Spec.Template.Labels {
					labels[k] = v
				}
				desired.Spec.Template.Labels = labels
			}
		}
		if existing.Annotations == nil {
			existing.Annotations = map[string]string{}
		}
		for key, value := range buildSourceAnnotations(req) {
			existing.Annotations[key] = value
		}
		return nil
	}
}
