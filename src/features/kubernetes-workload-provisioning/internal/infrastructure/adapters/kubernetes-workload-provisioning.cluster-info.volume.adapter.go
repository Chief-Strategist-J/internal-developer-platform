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
	"slices"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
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
	bound, err := collect(ctx, a, namespaces, a.listBoundClaims)
	page.Truncated, page.Partial = bound.Truncated, bound.Partial
	if err != nil {
		return page, err
	}
	volumes, partial, err := a.fetchVolumes(ctx, bound.Items)
	page.Partial = page.Partial || partial
	for _, pv := range volumes {
		if pv != nil {
			page.Items = append(page.Items, *pv)
		}
	}
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	return page, err
}

type boundClaim struct {
	namespace string
	claim     string
	volume    string
}

func (a *ClusterInfoAdapter) listBoundClaims(ctx context.Context, ns string) ([]boundClaim, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var claims *corev1.PersistentVolumeClaimList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		claims, e = cs.CoreV1().PersistentVolumeClaims(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := []boundClaim{}
	for _, pvc := range claims.Items {
		if pvc.Spec.VolumeName != "" {
			out = append(out, boundClaim{namespace: ns, claim: pvc.Name, volume: pvc.Spec.VolumeName})
		}
	}
	return out, claims.Continue != "", nil
}

func (a *ClusterInfoAdapter) fetchVolumes(ctx context.Context, claims []boundClaim) ([]*contracts.PersistentVolumeInfo, bool, error) {
	got, failed := make([]*contracts.PersistentVolumeInfo, len(claims)), make([]bool, len(claims))
	err := a.each(len(claims), func(i int) error {
		got[i], failed[i] = a.getVolume(ctx, claims[i])
		return nil
	})
	return got, slices.Contains(failed, true), err
}

func (a *ClusterInfoAdapter) getVolume(ctx context.Context, claim boundClaim) (*contracts.PersistentVolumeInfo, bool) {
	cs, err := a.clientset()
	if err != nil {
		return nil, true
	}
	var pv *corev1.PersistentVolume
	err = a.call(ctx, true, func(c context.Context) error {
		got, e := cs.CoreV1().PersistentVolumes().Get(c, claim.volume, metav1.GetOptions{})
		if k8serrors.IsNotFound(e) {
			return nil
		}
		pv = got
		return e
	})
	if err != nil {
		return nil, true
	}
	if pv == nil || pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.Namespace != claim.namespace || pv.Spec.ClaimRef.Name != claim.claim {
		return nil, false
	}
	info := toVolumeInfo(*pv)
	return &info, false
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
