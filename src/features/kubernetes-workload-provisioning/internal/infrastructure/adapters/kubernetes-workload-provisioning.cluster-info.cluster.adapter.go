/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER, CLUSTER PART (V.3 role 15)

 1. Role:
    - Cluster identity, nodes and the namespaces a tenant owns with quota and limit range detail.
 2. Invariants:
    - Namespaces are selected server side by the tenant label (fail closed: unlabelled namespaces are never shown).
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"net/url"
	"slices"
	"sort"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
)

func (a *ClusterInfoAdapter) Identity(ctx context.Context) (contracts.ClusterIdentity, error) {
	out := contracts.ClusterIdentity{Name: hostOnly(a.hostName())}
	cs, err := a.clientset()
	if err != nil {
		return out, err
	}
	err = a.call(ctx, true, func(context.Context) error {
		info, e := cs.Discovery().ServerVersion()
		if e != nil {
			return e
		}
		out.ServerVersion, out.Platform = info.GitVersion, info.Platform
		out.Provider = detectProvider(info.GitVersion)
		out.Reachable = true
		return nil
	})
	return out, err
}

func (a *ClusterInfoAdapter) hostName() string {
	if a.client == nil {
		return ""
	}
	return a.client.Host()
}

func hostOnly(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Host
}

func detectProvider(version string) string {
	for marker, name := range map[string]string{
		contracts.ProviderMarkerGKE: contracts.ProviderNameGKE, contracts.ProviderMarkerEKS: contracts.ProviderNameEKS,
		contracts.ProviderMarkerAKS: contracts.ProviderNameAKS, contracts.ProviderMarkerK3s: contracts.ProviderNameK3s,
	} {
		if strings.Contains(version, marker) {
			return name
		}
	}
	return contracts.ProviderNameUnknown
}

func (a *ClusterInfoAdapter) Nodes(ctx context.Context) (contracts.ListPage[contracts.NodeInfo], error) {
	page := contracts.ListPage[contracts.NodeInfo]{Items: []contracts.NodeInfo{}}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	var list *corev1.NodeList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Nodes().List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return page, err
	}
	for _, n := range list.Items {
		page.Items = append(page.Items, toNodeInfo(n))
	}
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	page.Truncated = list.Continue != ""
	return page, nil
}

func toNodeInfo(n corev1.Node) contracts.NodeInfo {
	out := contracts.NodeInfo{
		Name: n.Name, Roles: nodeRoles(n.Labels), Schedulable: !n.Spec.Unschedulable,
		KubeletVersion: n.Status.NodeInfo.KubeletVersion, OS: n.Status.NodeInfo.OperatingSystem,
		Architecture: n.Status.NodeInfo.Architecture, Zone: n.Labels[contracts.LabelNodeZone], Region: n.Labels[contracts.LabelNodeRegion],
		Capacity: amounts(n.Status.Capacity), Allocatable: amounts(n.Status.Allocatable),
		Conditions: []contracts.NodeCondition{}, Taints: []contracts.NodeTaint{},
	}
	for _, c := range n.Status.Conditions {
		out.Conditions = append(out.Conditions, contracts.NodeCondition{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason})
		if c.Type == corev1.NodeReady {
			out.Ready = c.Status == corev1.ConditionTrue
		}
	}
	for _, t := range n.Spec.Taints {
		out.Taints = append(out.Taints, contracts.NodeTaint{Key: t.Key, Value: t.Value, Effect: string(t.Effect)})
	}
	return out
}

func nodeRoles(labels map[string]string) []string {
	roles := []string{}
	for key := range labels {
		if strings.HasPrefix(key, contracts.LabelNodeRolePrefix) {
			roles = append(roles, strings.TrimPrefix(key, contracts.LabelNodeRolePrefix))
		}
	}
	sort.Strings(roles)
	return roles
}

func amounts(list corev1.ResourceList) contracts.ResourceAmounts {
	return contracts.ResourceAmounts{
		CPUMillis: list.Cpu().MilliValue(), MemoryBytes: list.Memory().Value(),
		Pods: list.Pods().Value(), EphemeralStorageBytes: list.StorageEphemeral().Value(),
	}
}

func (a *ClusterInfoAdapter) TenantNamespaces(ctx context.Context, tenantID string) (contracts.ListPage[contracts.NamespaceInfo], error) {
	page := contracts.ListPage[contracts.NamespaceInfo]{Items: []contracts.NamespaceInfo{}}
	if _, err := a.clientset(); err != nil || tenantID == "" {
		return page, err
	}
	owned, truncated, err := a.ownedNamespaces(ctx, tenantID)
	if err != nil {
		return page, err
	}
	page.Items, page.Truncated = make([]contracts.NamespaceInfo, len(owned)), truncated
	failed := make([]bool, len(owned))
	err = a.each(len(owned), func(i int) error {
		info := a.toNamespaceInfo(owned[i])
		var limitErr error
		info.Quotas, info.LimitRanges, limitErr = a.namespaceLimits(ctx, owned[i].Name)
		page.Items[i], failed[i] = info, limitErr != nil
		return nil
	})
	page.Partial = slices.Contains(failed, true)
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	return page, err
}

func (a *ClusterInfoAdapter) ownedNamespaces(ctx context.Context, tenantID string) ([]corev1.Namespace, bool, error) {
	seen, out, truncated := map[string]bool{}, []corev1.Namespace{}, false
	for _, key := range []string{a.params.TenantLabelKey, a.params.LegacyTenantLabel} {
		if key == "" {
			continue
		}
		list, err := a.namespacesByLabel(ctx, key, tenantID)
		if err != nil {
			return nil, false, err
		}
		for _, ns := range list.Items {
			if !seen[ns.Name] {
				seen[ns.Name] = true
				out = append(out, ns)
			}
		}
		truncated = truncated || list.Continue != ""
	}
	return out, truncated, nil
}

func (a *ClusterInfoAdapter) namespacesByLabel(ctx context.Context, key, tenantID string) (*corev1.NamespaceList, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	selector, err := tenantSelector(key, tenantID)
	if err != nil {
		return nil, err
	}
	var list *corev1.NamespaceList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Namespaces().List(c, metav1.ListOptions{LabelSelector: selector, Limit: int64(a.params.MaxItems)})
		return e
	})
	return list, err
}

func tenantSelector(key, tenantID string) (string, error) {
	req, err := labels.NewRequirement(key, selection.Equals, []string{tenantID})
	if err != nil {
		return "", sharedErrors.NewValidationError("tenant identifier is not a valid label value")
	}
	return req.String(), nil
}

func (a *ClusterInfoAdapter) toNamespaceInfo(ns corev1.Namespace) contracts.NamespaceInfo {
	return contracts.NamespaceInfo{
		ResourceVersion: ns.ResourceVersion,
		Name:            ns.Name, Status: string(ns.Status.Phase), Labels: a.sanitizeLabels(ns.Labels),
		Quotas: []contracts.QuotaUsage{}, LimitRanges: []contracts.LimitRangeInfo{}, CreatedAt: ns.CreationTimestamp.Time,
	}
}

func (a *ClusterInfoAdapter) namespaceLimits(ctx context.Context, namespace string) ([]contracts.QuotaUsage, []contracts.LimitRangeInfo, error) {
	quotas, ranges := []contracts.QuotaUsage{}, []contracts.LimitRangeInfo{}
	cs, err := a.clientset()
	if err != nil {
		return quotas, ranges, err
	}
	err = a.call(ctx, true, func(c context.Context) error {
		opts := metav1.ListOptions{Limit: int64(a.params.MaxItems)}
		q, e := cs.CoreV1().ResourceQuotas(namespace).List(c, opts)
		if e != nil {
			return e
		}
		l, e := cs.CoreV1().LimitRanges(namespace).List(c, opts)
		if e != nil {
			return e
		}
		quotas, ranges = quotaUsages(q.Items), limitRanges(l.Items)
		return nil
	})
	return quotas, ranges, err
}

func quotaUsages(items []corev1.ResourceQuota) []contracts.QuotaUsage {
	out := []contracts.QuotaUsage{}
	for _, q := range items {
		names := make([]string, 0, len(q.Status.Hard))
		for res := range q.Status.Hard {
			names = append(names, string(res))
		}
		sort.Strings(names)
		for _, res := range names {
			hard, used := q.Status.Hard[corev1.ResourceName(res)], q.Status.Used[corev1.ResourceName(res)]
			out = append(out, contracts.QuotaUsage{Name: q.Name, Resource: res, Hard: hard.String(), Used: used.String()})
		}
	}
	return out
}

func limitRanges(items []corev1.LimitRange) []contracts.LimitRangeInfo {
	out := []contracts.LimitRangeInfo{}
	for _, lr := range items {
		info := contracts.LimitRangeInfo{Name: lr.Name, Limits: []contracts.LimitRangeItem{}}
		for _, l := range lr.Spec.Limits {
			info.Limits = append(info.Limits, contracts.LimitRangeItem{
				Type: string(l.Type), Max: quantities(l.Max), Min: quantities(l.Min),
				Default: quantities(l.Default), DefaultRequest: quantities(l.DefaultRequest),
			})
		}
		out = append(out, info)
	}
	return out
}

func quantities(list corev1.ResourceList) map[string]string {
	out := map[string]string{}
	for name, q := range list {
		out[string(name)] = q.String()
	}
	return out
}
