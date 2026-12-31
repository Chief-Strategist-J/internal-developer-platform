/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TEARDOWN (V.3 role 06)

 1. Role:
    - Removes a running application: its autoscaler, deployment and service. The namespace and the image stay.
 2. Invariants:
    - Only objects owned by the caller's tenant are deleted; another tenant's workload reads as not found. Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (a *LiveKubernetesRolloutAdapter) TeardownWorkload(ctx context.Context, tenantID, namespace, name string) error {
	return instrument.ClientSpan(ctx, "k8s.rollout teardown_workload", func(ctx context.Context) error {
		if a.client == nil || tenantID == "" {
			return sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
		}
		missing := false
		err := a.attempt(ctx, "k8s.rollout teardown", func(opCtx context.Context) error {
			cs := a.client.Clientset()
			dep, err := cs.AppsV1().Deployments(namespace).Get(opCtx, name, metav1.GetOptions{})
			if k8serrors.IsNotFound(err) || (err == nil && !isOwnedWorkloadLabels(dep.Labels, tenantID)) {
				missing = true
				return nil
			}
			if err != nil {
				return err
			}
			hpas := cs.AutoscalingV2().HorizontalPodAutoscalers(namespace)
			if hpa, err := hpas.Get(opCtx, name, metav1.GetOptions{}); err == nil && isOwnedWorkloadLabels(hpa.Labels, tenantID) {
				if err := hpas.Delete(opCtx, name, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
					return err
				}
			} else if err != nil && !k8serrors.IsNotFound(err) {
				return err
			}
			services := cs.CoreV1().Services(namespace)
			if svc, err := services.Get(opCtx, name, metav1.GetOptions{}); err == nil && isOwnedWorkloadLabels(svc.Labels, tenantID) {
				if err := services.Delete(opCtx, name, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
					return err
				}
			} else if err != nil && !k8serrors.IsNotFound(err) {
				return err
			}
			if err := cs.AppsV1().Deployments(namespace).Delete(opCtx, name, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
				return err
			}
			return nil
		})
		if err == nil && missing {
			return sharedErrors.NewNotFoundError("no running application with that name in that namespace")
		}
		return err
	})
}
