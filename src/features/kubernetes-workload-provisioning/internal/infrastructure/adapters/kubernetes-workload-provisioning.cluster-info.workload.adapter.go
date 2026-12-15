/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER, WORKLOAD PART (V.3 role 15)

 1. Role:
    - Deployments, statefulsets, daemonsets, jobs, cronjobs, pods, autoscalers and events.
 2. Invariants:
    - Mounted volumes are reported as kind and NAME only; event text is redacted and bounded.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func toStorageClassInfo(sc storagev1.StorageClass) contracts.StorageClassInfo {
	out := contracts.StorageClassInfo{Name: sc.Name, Provisioner: sc.Provisioner, IsDefault: sc.Annotations[contracts.AnnotationDefaultClass] == "true"}
	if sc.ReclaimPolicy != nil {
		out.ReclaimPolicy = string(*sc.ReclaimPolicy)
	}
	if sc.VolumeBindingMode != nil {
		out.VolumeBindingMode = string(*sc.VolumeBindingMode)
	}
	if sc.AllowVolumeExpansion != nil {
		out.AllowVolumeExpansion = *sc.AllowVolumeExpansion
	}
	return out
}

func (a *ClusterInfoAdapter) Workloads(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.WorkloadInfo], error) {
	return collect(ctx, a, namespaces, a.listWorkloads)
}

func (a *ClusterInfoAdapter) listWorkloads(ctx context.Context, ns string) ([]contracts.WorkloadInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	opts := metav1.ListOptions{Limit: int64(a.params.MaxItems)}
	var out []contracts.WorkloadInfo
	var more bool
	err = a.call(ctx, true, func(c context.Context) error {
		deps, e1 := cs.AppsV1().Deployments(ns).List(c, opts)
		stss, e2 := cs.AppsV1().StatefulSets(ns).List(c, opts)
		dss, e3 := cs.AppsV1().DaemonSets(ns).List(c, opts)
		jobs, e4 := cs.BatchV1().Jobs(ns).List(c, opts)
		crons, e5 := cs.BatchV1().CronJobs(ns).List(c, opts)
		if e := firstError(e1, e2, e3, e4, e5); e != nil {
			return e
		}
		out = a.workloadRows(deps, stss, dss, jobs, crons)
		more = deps.Continue != "" || stss.Continue != "" || dss.Continue != "" || jobs.Continue != "" || crons.Continue != ""
		return nil
	})
	return out, more, err
}

func firstError(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func (a *ClusterInfoAdapter) workloadRows(deps *appsv1.DeploymentList, stss *appsv1.StatefulSetList, dss *appsv1.DaemonSetList, jobs *batchv1.JobList, crons *batchv1.CronJobList) []contracts.WorkloadInfo {
	out := []contracts.WorkloadInfo{}
	for _, d := range deps.Items {
		out = append(out, a.workload(contracts.WorkloadKindDeployment, d.ObjectMeta, d.Spec.Template.Spec, replicas(d.Spec.Replicas), d.Status.ReadyReplicas))
	}
	for _, s := range stss.Items {
		out = append(out, a.workload(contracts.WorkloadKindStateful, s.ObjectMeta, s.Spec.Template.Spec, replicas(s.Spec.Replicas), s.Status.ReadyReplicas))
	}
	for _, d := range dss.Items {
		out = append(out, a.workload(contracts.WorkloadKindDaemon, d.ObjectMeta, d.Spec.Template.Spec, d.Status.DesiredNumberScheduled, d.Status.NumberReady))
	}
	for _, j := range jobs.Items {
		out = append(out, a.workload(contracts.WorkloadKindJob, j.ObjectMeta, j.Spec.Template.Spec, replicas(j.Spec.Completions), j.Status.Succeeded))
	}
	for _, c := range crons.Items {
		out = append(out, a.workload(contracts.WorkloadKindCronJob, c.ObjectMeta, c.Spec.JobTemplate.Spec.Template.Spec, 0, int32(len(c.Status.Active))))
	}
	return out
}

func replicas(p *int32) int32 {
	if p == nil {
		return 1
	}
	return *p
}

func (a *ClusterInfoAdapter) workload(kind string, meta metav1.ObjectMeta, spec corev1.PodSpec, desired, ready int32) contracts.WorkloadInfo {
	return contracts.WorkloadInfo{
		Kind: kind, Namespace: meta.Namespace, Name: meta.Name, Desired: desired, Ready: ready,
		Images: containerImages(spec.Containers), Volumes: mountedVolumes(spec.Volumes),
		Labels: a.sanitizeLabels(meta.Labels), CreatedAt: meta.CreationTimestamp.Time,
		DeployRunID: truncate(meta.Annotations[a.params.DeployRunAnnotation], a.params.LabelValueMaxLen),
		CommitSHA:   truncate(meta.Annotations[contracts.CommitAnnotation], a.params.LabelValueMaxLen),
	}
}

func containerImages(containers []corev1.Container) []string {
	out := []string{}
	for _, c := range containers {
		out = append(out, c.Image)
	}
	return out
}

func mountedVolumes(volumes []corev1.Volume) []contracts.MountedVolume {
	out := []contracts.MountedVolume{}
	for _, v := range volumes {
		kind, name := volumeKind(v)
		out = append(out, contracts.MountedVolume{Kind: kind, Name: name})
	}
	return out
}

func volumeKind(v corev1.Volume) (string, string) {
	switch {
	case v.PersistentVolumeClaim != nil:
		return "persistentVolumeClaim", v.PersistentVolumeClaim.ClaimName
	case v.ConfigMap != nil:
		return "configMap", v.ConfigMap.Name
	case v.Secret != nil:
		return "secret", v.Secret.SecretName
	case v.EmptyDir != nil:
		return "emptyDir", v.Name
	case v.Projected != nil:
		return "projected", v.Name
	}
	return "other", v.Name
}

func (a *ClusterInfoAdapter) Pods(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.PodInfo], error) {
	return collect(ctx, a, namespaces, a.listPods)
}

func (a *ClusterInfoAdapter) listPods(ctx context.Context, ns string) ([]contracts.PodInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *corev1.PodList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Pods(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.PodInfo, 0, len(list.Items))
	for _, p := range list.Items {
		out = append(out, toPodInfo(p))
	}
	return out, list.Continue != "", nil
}

func toPodInfo(p corev1.Pod) contracts.PodInfo {
	out := contracts.PodInfo{
		Namespace: p.Namespace, Name: p.Name, Phase: string(p.Status.Phase), Node: p.Spec.NodeName,
		Images: containerImages(p.Spec.Containers), Requests: map[string]string{}, Limits: map[string]string{},
	}
	for _, cond := range p.Status.Conditions {
		if cond.Type == corev1.PodReady {
			out.Ready = cond.Status == corev1.ConditionTrue
		}
	}
	for _, cs := range p.Status.ContainerStatuses {
		out.Restarts += cs.RestartCount
		if t := cs.LastTerminationState.Terminated; t != nil && out.LastTerminationReason == "" {
			out.LastTerminationReason = t.Reason
		}
	}
	if len(p.OwnerReferences) > 0 {
		out.Owner = p.OwnerReferences[0].Kind + "/" + p.OwnerReferences[0].Name
	}
	out.Requests, out.Limits = podResources(p.Spec.Containers)
	return out
}

func podResources(containers []corev1.Container) (map[string]string, map[string]string) {
	requests, limits := corev1.ResourceList{}, corev1.ResourceList{}
	for _, c := range containers {
		addResources(requests, c.Resources.Requests)
		addResources(limits, c.Resources.Limits)
	}
	return quantities(requests), quantities(limits)
}

func addResources(total, add corev1.ResourceList) {
	for name, q := range add {
		sum := total[name].DeepCopy()
		sum.Add(q)
		total[name] = sum
	}
}

func (a *ClusterInfoAdapter) Autoscalers(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.AutoscalerInfo], error) {
	return collect(ctx, a, namespaces, a.listAutoscalers)
}

func (a *ClusterInfoAdapter) listAutoscalers(ctx context.Context, ns string) ([]contracts.AutoscalerInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	out := []contracts.AutoscalerInfo{}
	more := false
	err = a.call(ctx, true, func(c context.Context) error {
		list, e := cs.AutoscalingV2().HorizontalPodAutoscalers(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		if e != nil {
			return e
		}
		for _, h := range list.Items {
			out = append(out, contracts.AutoscalerInfo{
				Namespace: h.Namespace, Name: h.Name, TargetKind: h.Spec.ScaleTargetRef.Kind, TargetName: h.Spec.ScaleTargetRef.Name,
				MinReplicas: replicas(h.Spec.MinReplicas), MaxReplicas: h.Spec.MaxReplicas,
				CurrentReplicas: h.Status.CurrentReplicas, DesiredReplicas: h.Status.DesiredReplicas,
			})
		}
		more = list.Continue != ""
		return nil
	})
	return out, more, err
}

func (a *ClusterInfoAdapter) Events(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.EventInfo], error) {
	page, err := collect(ctx, a, namespaces, a.listEvents)
	sort.SliceStable(page.Items, func(i, j int) bool { return eventBefore(page.Items[i], page.Items[j]) })
	return page, err
}

func eventBefore(x, y contracts.EventInfo) bool {
	if (x.Type == contracts.EventTypeWarning) != (y.Type == contracts.EventTypeWarning) {
		return x.Type == contracts.EventTypeWarning
	}
	if !x.LastSeen.Equal(y.LastSeen) {
		return x.LastSeen.After(y.LastSeen)
	}
	return x.Namespace+x.ObjectName+x.Reason < y.Namespace+y.ObjectName+y.Reason
}

func (a *ClusterInfoAdapter) listEvents(ctx context.Context, ns string) ([]contracts.EventInfo, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, false, err
	}
	var list *corev1.EventList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		list, e = cs.CoreV1().Events(ns).List(c, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		return e
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]contracts.EventInfo, 0, len(list.Items))
	for _, ev := range list.Items {
		out = append(out, a.toEventInfo(ev))
	}
	return out, list.Continue != "", nil
}

func (a *ClusterInfoAdapter) toEventInfo(ev corev1.Event) contracts.EventInfo {
	seen := ev.LastTimestamp.Time
	if seen.IsZero() {
		seen = ev.EventTime.Time
	}
	if seen.IsZero() {
		seen = ev.CreationTimestamp.Time
	}
	return contracts.EventInfo{
		Namespace: ev.Namespace, Type: ev.Type, Reason: ev.Reason, Message: redactAndBound(ev.Message, a.params.EventMessageMaxLen),
		ObjectKind: ev.InvolvedObject.Kind, ObjectName: ev.InvolvedObject.Name, Count: ev.Count, LastSeen: seen,
	}
}
