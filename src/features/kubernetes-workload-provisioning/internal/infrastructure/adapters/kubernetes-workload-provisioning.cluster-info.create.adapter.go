/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER, CREATE PART (V.3 role 15)

 1. Role:
    - Creates a namespace (with an optional quota) and a persistent volume claim.
 2. Invariants:
    - Server-side dry run is a separate call; a failed quota create removes the namespace it just created.
    - Writes are never retried by the executor (non-idempotent). Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func createOptions(dryRun bool) metav1.CreateOptions {
	if dryRun {
		return metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}}
	}
	return metav1.CreateOptions{}
}

func (a *ClusterInfoAdapter) CreateNamespace(ctx context.Context, spec contracts.NamespaceCreateSpec, dryRun bool) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: spec.Name, Labels: spec.Labels}}
	err = a.call(ctx, false, func(c context.Context) error {
		_, e := cs.CoreV1().Namespaces().Create(c, ns, createOptions(dryRun))
		return e
	})
	if err != nil || dryRun || spec.Quota == nil {
		return err
	}
	if err = a.createQuota(ctx, spec); err != nil {
		a.removeNamespace(ctx, spec.Name)
	}
	return err
}

func (a *ClusterInfoAdapter) createQuota(ctx context.Context, spec contracts.NamespaceCreateSpec) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{Name: spec.QuotaName, Namespace: spec.Name},
		Spec: corev1.ResourceQuotaSpec{Hard: corev1.ResourceList{
			corev1.ResourceLimitsCPU:    resource.MustParse(spec.Quota.CPU),
			corev1.ResourceLimitsMemory: resource.MustParse(spec.Quota.Memory),
			corev1.ResourcePods:         resource.MustParse(spec.Quota.Pods),
		}},
	}
	return a.call(ctx, false, func(c context.Context) error {
		_, e := cs.CoreV1().ResourceQuotas(spec.Name).Create(c, quota, metav1.CreateOptions{})
		return e
	})
}

func (a *ClusterInfoAdapter) removeNamespace(ctx context.Context, name string) {
	cs, err := a.clientset()
	if err != nil {
		return
	}
	_ = a.call(ctx, false, func(c context.Context) error {
		return cs.CoreV1().Namespaces().Delete(c, name, metav1.DeleteOptions{})
	})
}

func (a *ClusterInfoAdapter) CreateClaim(ctx context.Context, req contracts.CreateClaimRequest, dryRun bool) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	size, err := resource.ParseQuantity(req.Size)
	if err != nil {
		return mapClusterError(err)
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: map[string]string{contracts.LabelManagedBy: contracts.ManagedByValue}},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.PersistentVolumeAccessMode(req.AccessMode)},
			StorageClassName: &req.StorageClass,
			Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
		},
	}
	return a.call(ctx, false, func(c context.Context) error {
		_, e := cs.CoreV1().PersistentVolumeClaims(req.Namespace).Create(c, pvc, createOptions(dryRun))
		return e
	})
}
