/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NAMESPACE OPERATIONS ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go implementations for Section 5 (get, update labels/annotations, delete, quotas, limits).
 2. Invariants:
    - Preserves tenant ownership labels; enforces optimistic resourceVersion when If-Match is supplied.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (a *ClusterInfoAdapter) GetNamespace(ctx context.Context, namespace string) (contracts.NamespaceInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.NamespaceInfo{}, err
	}
	var ns *corev1.Namespace
	err = a.call(ctx, true, func(c context.Context) (e error) {
		ns, e = cs.CoreV1().Namespaces().Get(c, namespace, metav1.GetOptions{})
		return e
	})
	if err != nil {
		return contracts.NamespaceInfo{}, err
	}
	info := a.toNamespaceInfo(*ns)
	info.Quotas, info.LimitRanges, err = a.namespaceLimits(ctx, ns.Name)
	recordRecovered(ctx, contracts.RecoveryNamespaceLimits, err)
	return info, nil
}

func (a *ClusterInfoAdapter) UpdateNamespace(ctx context.Context, namespace string, req contracts.UpdateNamespaceRequest, ifMatch string) (contracts.NamespaceInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.NamespaceInfo{}, err
	}
	var updated *corev1.Namespace
	err = a.call(ctx, false, func(c context.Context) error {
		ns, e := cs.CoreV1().Namespaces().Get(c, namespace, metav1.GetOptions{})
		if e != nil {
			return e
		}
		if ifMatch != "" && strings.Trim(ifMatch, `"`) != ns.ResourceVersion {
			return sharedErrors.NewPreconditionFailedError("namespace resourceVersion changed since read")
		}
		applyNamespaceMetaPatch(ns, req, a.params)
		updated, e = cs.CoreV1().Namespaces().Update(c, ns, metav1.UpdateOptions{})
		return e
	})
	if err != nil {
		return contracts.NamespaceInfo{}, err
	}
	info := a.toNamespaceInfo(*updated)
	info.Quotas, info.LimitRanges, err = a.namespaceLimits(ctx, updated.Name)
	recordRecovered(ctx, contracts.RecoveryNamespaceLimits, err)
	return info, nil
}

func applyNamespaceMetaPatch(ns *corev1.Namespace, req contracts.UpdateNamespaceRequest, p contracts.ClusterInfoParams) {
	if len(req.Labels) > 0 {
		if ns.Labels == nil {
			ns.Labels = map[string]string{}
		}
		for k, v := range req.Labels {
			if k == p.TenantLabelKey || k == p.LegacyTenantLabel {
				continue
			}
			ns.Labels[k] = v
		}
	}
	if len(req.Annotations) > 0 {
		if ns.Annotations == nil {
			ns.Annotations = map[string]string{}
		}
		for k, v := range req.Annotations {
			ns.Annotations[k] = v
		}
	}
}

func (a *ClusterInfoAdapter) DeleteNamespace(ctx context.Context, namespace string) error {
	return a.removeNamespace(ctx, namespace)
}

func (a *ClusterInfoAdapter) NamespaceQuotas(ctx context.Context, namespace string) (contracts.ListPage[contracts.QuotaUsage], error) {
	page := contracts.ListPage[contracts.QuotaUsage]{Items: []contracts.QuotaUsage{}}
	q, _, err := a.namespaceLimits(ctx, namespace)
	if err != nil {
		return page, err
	}
	page.Items = q
	return page, nil
}

func (a *ClusterInfoAdapter) NamespaceLimits(ctx context.Context, namespace string) (contracts.ListPage[contracts.LimitRangeInfo], error) {
	page := contracts.ListPage[contracts.LimitRangeInfo]{Items: []contracts.LimitRangeInfo{}}
	_, l, err := a.namespaceLimits(ctx, namespace)
	if err != nil {
		return page, err
	}
	page.Items = l
	return page, nil
}
