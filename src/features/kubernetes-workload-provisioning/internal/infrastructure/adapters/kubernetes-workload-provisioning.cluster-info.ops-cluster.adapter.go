/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER & NODE OPERATIONS ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go implementations for Section 3 (cluster connect, health, version, capabilities, namespaces)
    and Section 4 (node detail, node pods, node metrics, node events, cordon, uncordon, drain).
 2. Invariants:
    - All calls execute through ResilienceExecutor with bounded timeouts.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/discovery"
)

func (a *ClusterInfoAdapter) Connect(ctx context.Context, clusterID string) (contracts.ClusterConnectResult, error) {
	now := time.Now().UTC()
	out := contracts.ClusterConnectResult{ClusterID: clusterID, CheckedAt: now}
	cs, err := a.clientset()
	if err != nil {
		out.Reason = "cluster client is not configured"
		return out, nil
	}
	var info *version.Info
	start := time.Now()
	err = a.call(ctx, true, func(context.Context) (e error) {
		info, e = cs.Discovery().ServerVersion()
		return e
	})
	out.LatencyMs = time.Since(start).Milliseconds()
	if err != nil || info == nil {
		out.Reason = "cluster endpoint unreachable"
		return out, nil
	}
	out.Connected, out.Reachable = true, true
	out.ServerVersion, out.Platform = info.GitVersion, info.Platform
	out.Provider = detectProvider(info.GitVersion)
	return out, nil
}

func (a *ClusterInfoAdapter) Version(ctx context.Context, clusterID string) (contracts.ClusterVersionInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.ClusterVersionInfo{}, err
	}
	var info *version.Info
	err = a.call(ctx, true, func(context.Context) (e error) {
		info, e = cs.Discovery().ServerVersion()
		return e
	})
	if err != nil {
		return contracts.ClusterVersionInfo{}, err
	}
	return contracts.ClusterVersionInfo{
		ClusterID: clusterID, GitVersion: info.GitVersion, Major: info.Major, Minor: info.Minor,
		Platform: info.Platform, Provider: detectProvider(info.GitVersion),
		GoVersion: info.GoVersion, Compiler: info.Compiler, BuildDate: info.BuildDate,
	}, nil
}

func (a *ClusterInfoAdapter) Health(ctx context.Context, clusterID string) (contracts.ClusterHealthReport, error) {
	out := contracts.ClusterHealthReport{
		ClusterID: clusterID, Status: "Unreachable", PodsByPhase: map[string]int{},
		Components: []contracts.ComponentHealth{}, CheckedAt: time.Now().UTC(),
	}
	cs, err := a.clientset()
	if err != nil {
		out.Partial = true
		return out, nil
	}
	if err := a.call(ctx, true, func(context.Context) error { _, e := cs.Discovery().ServerVersion(); return e }); err != nil {
		out.Partial = true
		return out, nil
	}
	out.Reachable = true
	a.populateHealthStats(ctx, &out)
	return out, nil
}

func (a *ClusterInfoAdapter) populateHealthStats(ctx context.Context, out *contracts.ClusterHealthReport) {
	nodes, nErr := a.Nodes(ctx)
	for _, n := range nodes.Items {
		if n.Ready {
			out.NodesReady++
		} else {
			out.NodesNotReady++
		}
	}
	comps, cErr := a.listComponents(ctx)
	out.Components = comps
	out.Partial = nErr != nil || cErr != nil || nodes.Partial
	out.Status = "Healthy"
	if out.NodesNotReady > 0 || out.Partial || anyComponentUnhealthy(comps) {
		out.Status = "Degraded"
	}
}

func anyComponentUnhealthy(comps []contracts.ComponentHealth) bool {
	for _, c := range comps {
		if !c.Healthy {
			return true
		}
	}
	return false
}

func (a *ClusterInfoAdapter) listComponents(ctx context.Context) ([]contracts.ComponentHealth, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	out := []contracts.ComponentHealth{}
	err = a.call(ctx, true, func(c context.Context) error {
		list, e := cs.CoreV1().ComponentStatuses().List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		if k8serrors.IsNotFound(e) || k8serrors.IsForbidden(e) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, csItem := range list.Items {
			out = append(out, toComponentHealth(csItem))
		}
		return nil
	})
	return out, err
}

func toComponentHealth(item corev1.ComponentStatus) contracts.ComponentHealth {
	ch := contracts.ComponentHealth{Name: item.Name}
	for _, cond := range item.Conditions {
		if cond.Type == corev1.ComponentHealthy {
			ch.Healthy = cond.Status == corev1.ConditionTrue
			ch.Message = cond.Message
		}
	}
	return ch
}

func (a *ClusterInfoAdapter) Capabilities(ctx context.Context, clusterID string) (contracts.ClusterCapabilities, error) {
	out := contracts.ClusterCapabilities{ClusterID: clusterID, Groups: []contracts.APIGroupCapability{}}
	cs, err := a.clientset()
	if err != nil {
		return out, err
	}
	var lists []*metav1.APIResourceList
	err = a.call(ctx, true, func(context.Context) error {
		_, res, e := cs.Discovery().ServerGroupsAndResources()
		lists = res
		if e != nil && discovery.IsGroupDiscoveryFailedError(e) {
			out.Partial = true
			return nil
		}
		return e
	})
	if err != nil {
		return out, err
	}
	return mapCapabilities(out, lists, a.params.MaxItems), nil
}

func mapCapabilities(out contracts.ClusterCapabilities, lists []*metav1.APIResourceList, maxItems int) contracts.ClusterCapabilities {
	for _, rl := range lists {
		if len(out.Groups) >= maxItems {
			out.Truncated = true
			break
		}
		out.Groups = append(out.Groups, toAPIGroupCapability(rl))
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].GroupVersion < out.Groups[j].GroupVersion })
	return out
}

func toAPIGroupCapability(rl *metav1.APIResourceList) contracts.APIGroupCapability {
	res := make([]contracts.APIResourceCapability, 0, len(rl.APIResources))
	for _, r := range rl.APIResources {
		res = append(res, contracts.APIResourceCapability{
			Name: r.Name, Kind: r.Kind, Namespaced: r.Namespaced, Verbs: append([]string{}, r.Verbs...),
		})
	}
	return contracts.APIGroupCapability{GroupVersion: rl.GroupVersion, Resources: res}
}

func (a *ClusterInfoAdapter) AllNamespaces(ctx context.Context) (contracts.ListPage[contracts.NamespaceInfo], error) {
	page := contracts.ListPage[contracts.NamespaceInfo]{Items: []contracts.NamespaceInfo{}}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	var list *corev1.NamespaceList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Namespaces().List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return page, err
	}
	page.Truncated = list.Continue != ""
	for _, ns := range list.Items {
		info := a.toNamespaceInfo(ns)
		q, l, qErr := a.namespaceLimits(ctx, ns.Name)
		if qErr != nil {
			page.Partial = true
		}
		info.Quotas, info.LimitRanges = q, l
		page.Items = append(page.Items, info)
	}
	sort.Slice(page.Items, func(i, j int) bool { return page.Items[i].Name < page.Items[j].Name })
	return page, nil
}

func (a *ClusterInfoAdapter) NodeDetail(ctx context.Context, nodeName string) (contracts.NodeDetailInfo, error) {
	n, err := a.getRawNode(ctx, nodeName)
	if err != nil {
		return contracts.NodeDetailInfo{}, err
	}
	addrs := make([]contracts.NodeAddress, 0, len(n.Status.Addresses))
	for _, addr := range n.Status.Addresses {
		addrs = append(addrs, contracts.NodeAddress{Type: string(addr.Type), Address: addr.Address})
	}
	return contracts.NodeDetailInfo{
		NodeInfo: toNodeInfo(*n), Labels: a.sanitizeLabels(n.Labels), Annotations: a.sanitizeLabels(n.Annotations),
		Addresses: addrs, PodCIDR: n.Spec.PodCIDR, ContainerRuntime: n.Status.NodeInfo.ContainerRuntimeVersion,
		KernelVersion: n.Status.NodeInfo.KernelVersion, CreatedAt: n.CreationTimestamp.Time,
	}, nil
}

func (a *ClusterInfoAdapter) getRawNode(ctx context.Context, nodeName string) (*corev1.Node, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	var node *corev1.Node
	err = a.call(ctx, true, func(c context.Context) (e error) {
		node, e = cs.CoreV1().Nodes().Get(c, nodeName, metav1.GetOptions{})
		return e
	})
	return node, err
}

func (a *ClusterInfoAdapter) NodePods(ctx context.Context, nodeName string) (contracts.ListPage[contracts.PodInfo], error) {
	page := contracts.ListPage[contracts.PodInfo]{Items: []contracts.PodInfo{}}
	if _, err := a.getRawNode(ctx, nodeName); err != nil {
		return page, err
	}
	list, err := a.listRawPodsByNode(ctx, nodeName)
	if err != nil {
		return page, err
	}
	for _, p := range list.Items {
		page.Items = append(page.Items, toPodInfo(p))
	}
	page.Truncated = list.Continue != ""
	sort.Slice(page.Items, func(i, j int) bool {
		return page.Items[i].Namespace+page.Items[i].Name < page.Items[j].Namespace+page.Items[j].Name
	})
	return page, nil
}

func (a *ClusterInfoAdapter) listRawPodsByNode(ctx context.Context, nodeName string) (*corev1.PodList, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	var list *corev1.PodList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		opts := metav1.ListOptions{FieldSelector: "spec.nodeName=" + nodeName, Limit: int64(a.params.MaxItems)}
		list, e = cs.CoreV1().Pods("").List(c, opts)
		return e
	})
	return list, err
}

func (a *ClusterInfoAdapter) NodeMetrics(ctx context.Context, nodeName string) (contracts.NodeMetricsInfo, error) {
	node, err := a.getRawNode(ctx, nodeName)
	if err != nil {
		return contracts.NodeMetricsInfo{}, err
	}
	pods, err := a.listRawPodsByNode(ctx, nodeName)
	if err != nil {
		return contracts.NodeMetricsInfo{}, err
	}
	var live nodeUsage
	if err := a.readUsage(ctx, &live, "nodes", nodeName); err != nil {
		return contracts.NodeMetricsInfo{}, err
	}
	usage := amounts(live.Usage)
	req, lim, active := sumPodResourcesOnNode(pods.Items)
	capAmt, allocAmt := amounts(node.Status.Capacity), amounts(node.Status.Allocatable)
	return contracts.NodeMetricsInfo{
		NodeName: nodeName, Capacity: capAmt, Allocatable: allocAmt, Requested: req, Limits: lim,
		Usage: usage, CPUUtilizationPct: pctRatio(usage.CPUMillis, allocAmt.CPUMillis),
		MemoryUtilizationPct: pctRatio(usage.MemoryBytes, allocAmt.MemoryBytes), PodCount: active,
	}, nil
}

func sumPodResourcesOnNode(pods []corev1.Pod) (contracts.ResourceAmounts, contracts.ResourceAmounts, int) {
	reqList, limList := corev1.ResourceList{}, corev1.ResourceList{}
	active := 0
	for _, p := range pods {
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		active++
		for _, c := range p.Spec.Containers {
			addResources(reqList, c.Resources.Requests)
			addResources(limList, c.Resources.Limits)
		}
	}
	return amounts(reqList), amounts(limList), active
}

func pctRatio(used, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(used*10000/total) / 100.0
}

func (a *ClusterInfoAdapter) NodeEvents(ctx context.Context, nodeName string) (contracts.ListPage[contracts.EventInfo], error) {
	page := contracts.ListPage[contracts.EventInfo]{Items: []contracts.EventInfo{}}
	if _, err := a.getRawNode(ctx, nodeName); err != nil {
		return page, err
	}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	var list *corev1.EventList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		opts := metav1.ListOptions{FieldSelector: "involvedObject.kind=Node,involvedObject.name=" + nodeName, Limit: int64(a.params.MaxItems)}
		list, e = cs.CoreV1().Events("").List(c, opts)
		return e
	})
	if err != nil {
		return page, err
	}
	for _, ev := range list.Items {
		page.Items = append(page.Items, a.toEventInfo(ev))
	}
	sort.SliceStable(page.Items, func(i, j int) bool { return eventBefore(page.Items[i], page.Items[j]) })
	page.Truncated = list.Continue != ""
	return page, nil
}

func (a *ClusterInfoAdapter) CordonNode(ctx context.Context, nodeName string, unschedulable bool) (contracts.NodeInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.NodeInfo{}, err
	}
	var updated *corev1.Node
	err = a.call(ctx, false, func(c context.Context) error {
		n, e := cs.CoreV1().Nodes().Get(c, nodeName, metav1.GetOptions{})
		if e != nil {
			return e
		}
		n.Spec.Unschedulable = unschedulable
		updated, e = cs.CoreV1().Nodes().Update(c, n, metav1.UpdateOptions{})
		return e
	})
	if err != nil {
		return contracts.NodeInfo{}, err
	}
	return toNodeInfo(*updated), nil
}

func (a *ClusterInfoAdapter) DrainNode(ctx context.Context, nodeName string, req contracts.DrainNodeRequest) (contracts.DrainNodeResult, error) {
	res := contracts.DrainNodeResult{NodeName: nodeName, DryRun: req.DryRun, EvictedPods: []string{}, SkippedPods: []string{}}
	if err := a.prepareDrainCordon(ctx, nodeName, req.DryRun); err != nil {
		return res, err
	}
	res.Cordoned = true
	pods, err := a.listRawPodsByNode(ctx, nodeName)
	if err != nil {
		return res, err
	}
	return a.evictNodePods(ctx, res, pods.Items, req)
}

func (a *ClusterInfoAdapter) prepareDrainCordon(ctx context.Context, nodeName string, dryRun bool) error {
	if dryRun {
		_, err := a.getRawNode(ctx, nodeName)
		return err
	}
	_, err := a.CordonNode(ctx, nodeName, true)
	return err
}

func (a *ClusterInfoAdapter) evictNodePods(ctx context.Context, res contracts.DrainNodeResult, pods []corev1.Pod, req contracts.DrainNodeRequest) (contracts.DrainNodeResult, error) {
	ignoreDS := req.IgnoreDaemonSets == nil || *req.IgnoreDaemonSets
	for _, p := range pods {
		if shouldSkipDrainPod(p, ignoreDS, req.DeleteEmptyDirData, req.Force) {
			res.SkippedPods = append(res.SkippedPods, p.Namespace+"/"+p.Name)
			continue
		}
		if err := a.evictSinglePod(ctx, p, req); err != nil {
			return res, err
		}
		res.EvictedPods = append(res.EvictedPods, p.Namespace+"/"+p.Name)
	}
	return res, nil
}

func shouldSkipDrainPod(p corev1.Pod, ignoreDS, deleteEmptyDir, force bool) bool {
	if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
		return true
	}
	if _, mirror := p.Annotations["kubernetes.io/config.mirror"]; mirror {
		return true
	}
	if isDaemonSetPod(p) && ignoreDS {
		return true
	}
	if !force && !deleteEmptyDir && hasEmptyDirVolume(p) {
		return false
	}
	return false
}

func isDaemonSetPod(p corev1.Pod) bool {
	for _, ref := range p.OwnerReferences {
		if ref.Kind == contracts.WorkloadKindDaemon {
			return true
		}
	}
	return false
}

func hasEmptyDirVolume(p corev1.Pod) bool {
	for _, v := range p.Spec.Volumes {
		if v.EmptyDir != nil {
			return true
		}
	}
	return false
}

func (a *ClusterInfoAdapter) evictSinglePod(ctx context.Context, p corev1.Pod, req contracts.DrainNodeRequest) error {
	if isDaemonSetPod(p) {
		return sharedErrors.NewRuleViolationError("DAEMONSET_POD_BLOCKED", "cannot drain DaemonSet pod "+p.Namespace+"/"+p.Name+" when ignoreDaemonSets is false")
	}
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	eviction := &policyv1.Eviction{
		ObjectMeta:    metav1.ObjectMeta{Name: p.Name, Namespace: p.Namespace},
		DeleteOptions: &metav1.DeleteOptions{GracePeriodSeconds: req.GracePeriodSeconds},
	}
	if req.DryRun {
		eviction.DeleteOptions.DryRun = []string{metav1.DryRunAll}
	}
	return a.call(ctx, false, func(c context.Context) error {
		e := cs.PolicyV1().Evictions(p.Namespace).Evict(c, eviction)
		if k8serrors.IsNotFound(e) {
			return nil
		}
		return e
	})
}
