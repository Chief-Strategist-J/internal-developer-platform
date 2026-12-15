/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER, VOLUME PART (V.3 role 15)

 1. Role:
    - Persistent volume claims with the pods using them, persistent volumes and storage classes.
 2. Invariants:
    - Persistent volumes are shown only when their claim lives in a namespace the tenant may see.
    - Volume snapshots are not read (no snapshot client). Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (a *ClusterInfoAdapter) Claims(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ClaimInfo], error) {
	return collect(ctx, a, namespaces, a.listClaims)
}

func (a *ClusterInfoAdapter) listClaims(ctx context.Context, ns string) ([]contracts.ClaimInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var claims *corev1.PersistentVolumeClaimList
	var pods *corev1.PodList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		if claims, e = cs.CoreV1().PersistentVolumeClaims(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)}); e != nil {
			return e
		}
		pods, e = cs.CoreV1().Pods(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	users := claimUsers(pods.Items)
	out := make([]contracts.ClaimInfo, 0, len(claims.Items))
	for _, pvc := range claims.Items {
		out = append(out, toClaimInfo(pvc, users[pvc.Name]))
	}
	return out, claims.Continue != "", nil
}

func claimUsers(pods []corev1.Pod) map[string][]string {
	users := map[string][]string{}
	for _, pod := range pods {
		for _, v := range pod.Spec.Volumes {
			if v.PersistentVolumeClaim != nil {
				users[v.PersistentVolumeClaim.ClaimName] = append(users[v.PersistentVolumeClaim.ClaimName], pod.Name)
			}
		}
	}
	return users
}

func toClaimInfo(pvc corev1.PersistentVolumeClaim, usedBy []string) contracts.ClaimInfo {
	requested := pvc.Spec.Resources.Requests[corev1.ResourceName(contracts.StorageResource)]
	capacity := pvc.Status.Capacity[corev1.ResourceName(contracts.StorageResource)]
	out := contracts.ClaimInfo{
		Namespace: pvc.Namespace, Name: pvc.Name, Phase: string(pvc.Status.Phase), Requested: requested.String(), Capacity: capacity.String(),
		AccessModes: accessModes(pvc.Spec.AccessModes), VolumeName: pvc.Spec.VolumeName, UsedByPods: append([]string{}, usedBy...), CreatedAt: pvc.CreationTimestamp.Time,
	}
	if pvc.Spec.StorageClassName != nil {
		out.StorageClass = *pvc.Spec.StorageClassName
	}
	if pvc.Spec.VolumeMode != nil {
		out.VolumeMode = string(*pvc.Spec.VolumeMode)
	}
	return out
}

func accessModes(modes []corev1.PersistentVolumeAccessMode) []string {
	out := []string{}
	for _, m := range modes {
		out = append(out, string(m))
	}
	return out
}

func (a *ClusterInfoAdapter) PersistentVolumes(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.PersistentVolumeInfo], error) {
	page := contracts.ListPage[contracts.PersistentVolumeInfo]{Items: []contracts.PersistentVolumeInfo{}}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	var list *corev1.PersistentVolumeList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().PersistentVolumes().List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return page, err
	}
	visible := stringSet(namespaces)
	for _, pv := range list.Items {
		if pv.Spec.ClaimRef != nil && visible[pv.Spec.ClaimRef.Namespace] {
			page.Items = append(page.Items, toVolumeInfo(pv))
		}
	}
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	page.Truncated = list.Continue != ""
	return page, nil
}

func stringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, v := range values {
		out[v] = true
	}
	return out
}

func toVolumeInfo(pv corev1.PersistentVolume) contracts.PersistentVolumeInfo {
	capacity := pv.Spec.Capacity[corev1.ResourceName(contracts.StorageResource)]
	out := contracts.PersistentVolumeInfo{
		Name: pv.Name, Capacity: capacity.String(), AccessModes: accessModes(pv.Spec.AccessModes),
		ReclaimPolicy: string(pv.Spec.PersistentVolumeReclaimPolicy), Phase: string(pv.Status.Phase),
		ClaimNamespace: pv.Spec.ClaimRef.Namespace, ClaimName: pv.Spec.ClaimRef.Name,
		StorageClass: pv.Spec.StorageClassName, SourceType: volumeSourceType(pv.Spec.PersistentVolumeSource),
	}
	if pv.Spec.VolumeMode != nil {
		out.VolumeMode = string(*pv.Spec.VolumeMode)
	}
	return out
}

func volumeSourceType(s corev1.PersistentVolumeSource) string {
	for _, c := range []struct {
		name string
		set  bool
	}{
		{"csi", s.CSI != nil}, {"nfs", s.NFS != nil}, {"hostPath", s.HostPath != nil}, {"local", s.Local != nil},
		{"gcePersistentDisk", s.GCEPersistentDisk != nil}, {"awsElasticBlockStore", s.AWSElasticBlockStore != nil},
		{"azureDisk", s.AzureDisk != nil}, {"azureFile", s.AzureFile != nil}, {"iscsi", s.ISCSI != nil},
		{"rbd", s.RBD != nil}, {"cephfs", s.CephFS != nil}, {"fc", s.FC != nil},
	} {
		if c.set {
			return c.name
		}
	}
	return "other"
}

func (a *ClusterInfoAdapter) StorageClasses(ctx context.Context) (contracts.ListPage[contracts.StorageClassInfo], error) {
	page := contracts.ListPage[contracts.StorageClassInfo]{Items: []contracts.StorageClassInfo{}}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	err = a.call(ctx, true, func(c context.Context) error {
		list, e := cs.StorageV1().StorageClasses().List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		if e != nil {
			return e
		}
		for _, sc := range list.Items {
			page.Items = append(page.Items, toStorageClassInfo(sc))
		}
		page.Truncated = list.Continue != ""
		return nil
	})
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	return page, err
}
