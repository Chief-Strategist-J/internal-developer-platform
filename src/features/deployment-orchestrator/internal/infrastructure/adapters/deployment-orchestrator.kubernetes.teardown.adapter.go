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
	"k8s.io/client-go/kubernetes"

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
		err := a.attempt(ctx, "k8s.rollout teardown", func(opCtx context.Context) (err error) {
			missing, err = deleteOwnedWorkload(opCtx, a.client.Clientset(), tenantID, namespace, name)
			return err
		})
		if err == nil && missing {
			return sharedErrors.NewNotFoundError("no running application with that name in that namespace")
		}
		return err
	})
}

func deleteOwnedWorkload(ctx context.Context, cs kubernetes.Interface, tenantID, namespace, name string) (bool, error) {
	dep, err := cs.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) || (err == nil && !isOwnedWorkloadLabels(dep.Labels, tenantID)) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	hpas := cs.AutoscalingV2().HorizontalPodAutoscalers(namespace)
	hpa, getErr := hpas.Get(ctx, name, metav1.GetOptions{})
	if err := removeOwned(tenantID, hpa, getErr, func() error { return hpas.Delete(ctx, name, metav1.DeleteOptions{}) }); err != nil {
		return false, err
	}
	services := cs.CoreV1().Services(namespace)
	svc, getErr := services.Get(ctx, name, metav1.GetOptions{})
	if err := removeOwned(tenantID, svc, getErr, func() error { return services.Delete(ctx, name, metav1.DeleteOptions{}) }); err != nil {
		return false, err
	}
	err = cs.AppsV1().Deployments(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

func removeOwned(tenantID string, object metav1.Object, getErr error, remove func() error) error {
	if k8serrors.IsNotFound(getErr) || (getErr == nil && !isOwnedWorkloadLabels(object.GetLabels(), tenantID)) {
		return nil
	}
	if getErr != nil {
		return getErr
	}
	if err := remove(); err != nil && !k8serrors.IsNotFound(err) {
		return err
	}
	return nil
}
