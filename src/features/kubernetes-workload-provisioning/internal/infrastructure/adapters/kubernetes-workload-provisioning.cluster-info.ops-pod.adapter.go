/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POD OPERATIONS ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go operations for Section 7 (pod detail, containers, logs, events, metrics, delete).
 2. Invariants:
    - Log streams are bounded and redacted for secret-like strings; mounted volumes expose kind/name only.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"io"
	"sort"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (a *ClusterInfoAdapter) getRawPod(ctx context.Context, namespace, podName string) (*corev1.Pod, error) {
	cs, err := a.clientset()
	if err != nil {
		return nil, err
	}
	var pod *corev1.Pod
	err = a.call(ctx, true, func(c context.Context) (e error) {
		pod, e = cs.CoreV1().Pods(namespace).Get(c, podName, metav1.GetOptions{})
		return e
	})
	return pod, err
}

func (a *ClusterInfoAdapter) GetPod(ctx context.Context, namespace, podName string) (contracts.PodDetailInfo, error) {
	p, err := a.getRawPod(ctx, namespace, podName)
	if err != nil {
		return contracts.PodDetailInfo{}, err
	}
	return contracts.PodDetailInfo{
		PodInfo: toPodInfo(*p), PodIP: p.Status.PodIP, HostIP: p.Status.HostIP,
		QoSClass: string(p.Status.QOSClass), ServiceAccount: p.Spec.ServiceAccountName,
		Labels: a.sanitizeLabels(p.Labels), Annotations: a.sanitizeLabels(p.Annotations),
		Conditions: mapPodConditions(p.Status.Conditions), Containers: extractAllContainers(*p),
		Volumes: mountedVolumes(p.Spec.Volumes), ResourceVersion: p.ResourceVersion, CreatedAt: p.CreationTimestamp.Time,
	}, nil
}

func mapPodConditions(conds []corev1.PodCondition) []contracts.PodConditionInfo {
	out := make([]contracts.PodConditionInfo, 0, len(conds))
	for _, c := range conds {
		out = append(out, contracts.PodConditionInfo{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	return out
}

func extractAllContainers(p corev1.Pod) []contracts.ContainerInfo {
	statusByName := map[string]corev1.ContainerStatus{}
	for _, cs := range p.Status.InitContainerStatuses {
		statusByName[cs.Name] = cs
	}
	for _, cs := range p.Status.ContainerStatuses {
		statusByName[cs.Name] = cs
	}
	out := make([]contracts.ContainerInfo, 0, len(p.Spec.InitContainers)+len(p.Spec.Containers))
	for _, c := range p.Spec.InitContainers {
		out = append(out, toContainerInfo(c, statusByName[c.Name], true))
	}
	for _, c := range p.Spec.Containers {
		out = append(out, toContainerInfo(c, statusByName[c.Name], false))
	}
	return out
}

func toContainerInfo(c corev1.Container, st corev1.ContainerStatus, init bool) contracts.ContainerInfo {
	ports := make([]contracts.ContainerPortInfo, 0, len(c.Ports))
	for _, p := range c.Ports {
		ports = append(ports, contracts.ContainerPortInfo{Name: p.Name, ContainerPort: p.ContainerPort, Protocol: string(p.Protocol)})
	}
	mounts := make([]string, 0, len(c.VolumeMounts))
	for _, m := range c.VolumeMounts {
		mounts = append(mounts, m.Name+":"+m.MountPath)
	}
	state, reason, lastTerm := extractContainerState(st)
	return contracts.ContainerInfo{
		Name: c.Name, Image: c.Image, Init: init, Ready: st.Ready, RestartCount: st.RestartCount,
		State: state, StateReason: reason, LastTerminationReason: lastTerm, Ports: ports,
		Requests: quantities(c.Resources.Requests), Limits: quantities(c.Resources.Limits), VolumeMounts: mounts,
	}
}

func extractContainerState(st corev1.ContainerStatus) (string, string, string) {
	state, reason, lastTerm := "unknown", "", ""
	switch {
	case st.State.Running != nil:
		state = "running"
	case st.State.Waiting != nil:
		state, reason = "waiting", st.State.Waiting.Reason
	case st.State.Terminated != nil:
		state, reason = "terminated", st.State.Terminated.Reason
	}
	if st.LastTerminationState.Terminated != nil {
		lastTerm = st.LastTerminationState.Terminated.Reason
	}
	return state, reason, lastTerm
}

func (a *ClusterInfoAdapter) PodContainers(ctx context.Context, namespace, podName string) (contracts.ListPage[contracts.ContainerInfo], error) {
	page := contracts.ListPage[contracts.ContainerInfo]{Items: []contracts.ContainerInfo{}}
	p, err := a.getRawPod(ctx, namespace, podName)
	if err != nil {
		return page, err
	}
	page.Items = extractAllContainers(*p)
	return page, nil
}

func (a *ClusterInfoAdapter) PodLogs(ctx context.Context, namespace, podName string, q contracts.PodLogsQuery) (contracts.PodLogsResponse, error) {
	out := contracts.PodLogsResponse{Namespace: namespace, PodName: podName, Container: q.Container, Lines: []string{}}
	pod, err := a.getRawPod(ctx, namespace, podName)
	if err != nil {
		return out, err
	}
	container, err := resolveLogContainer(*pod, q.Container)
	if err != nil {
		return out, err
	}
	out.Container = container
	raw, trunc, err := a.streamPodLogs(ctx, namespace, podName, container, q)
	if err != nil {
		return out, err
	}
	out.Lines, out.Truncated = sanitizeLogLines(raw, a.params.EventMessageMaxLen), trunc
	return out, nil
}

func resolveLogContainer(pod corev1.Pod, requested string) (string, error) {
	if requested == "" {
		if len(pod.Spec.Containers) > 0 {
			return pod.Spec.Containers[0].Name, nil
		}
		return "", nil
	}
	for _, c := range pod.Spec.Containers {
		if c.Name == requested {
			return requested, nil
		}
	}
	for _, c := range pod.Spec.InitContainers {
		if c.Name == requested {
			return requested, nil
		}
	}
	return "", sharedErrors.NewNotFoundError("container not found in pod: " + requested)
}

func (a *ClusterInfoAdapter) streamPodLogs(ctx context.Context, ns, podName, container string, q contracts.PodLogsQuery) (string, bool, error) {
	cs, err := a.clientset()
	if err != nil {
		return "", false, err
	}
	opts := buildPodLogOptions(container, q)
	var data []byte
	var truncated bool
	err = a.call(ctx, true, func(c context.Context) error {
		stream, e := cs.CoreV1().Pods(ns).GetLogs(podName, opts).Stream(c)
		if e != nil {
			return e
		}
		defer stream.Close()
		buf, rErr := io.ReadAll(io.LimitReader(stream, int64(contracts.MaxLogBytes)+1))
		if rErr != nil {
			return rErr
		}
		if len(buf) > contracts.MaxLogBytes {
			truncated = true
			buf = buf[:contracts.MaxLogBytes]
		}
		data = buf
		return nil
	})
	return string(data), truncated, err
}

func buildPodLogOptions(container string, q contracts.PodLogsQuery) *corev1.PodLogOptions {
	opts := &corev1.PodLogOptions{
		Container: container, TailLines: &q.TailLines, Timestamps: q.Timestamps, Previous: q.Previous,
	}
	if q.SinceSeconds > 0 {
		opts.SinceSeconds = &q.SinceSeconds
	}
	return opts
}

func sanitizeLogLines(raw string, maxLen int) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	out := make([]string, 0, len(parts))
	limit := max(512, maxLen)
	for _, line := range parts {
		out = append(out, redactAndBound(line, limit))
	}
	return out
}

func (a *ClusterInfoAdapter) PodEvents(ctx context.Context, namespace, podName string) (contracts.ListPage[contracts.EventInfo], error) {
	page := contracts.ListPage[contracts.EventInfo]{Items: []contracts.EventInfo{}}
	if _, err := a.getRawPod(ctx, namespace, podName); err != nil {
		return page, err
	}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	var list *corev1.EventList
	err = a.call(ctx, true, func(c context.Context) (e error) {
		opts := metav1.ListOptions{FieldSelector: "involvedObject.kind=Pod,involvedObject.name=" + podName, Limit: int64(a.params.MaxItems)}
		list, e = cs.CoreV1().Events(namespace).List(c, opts)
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

func (a *ClusterInfoAdapter) PodMetrics(ctx context.Context, namespace, podName string) (contracts.PodMetricsInfo, error) {
	p, err := a.getRawPod(ctx, namespace, podName)
	if err != nil {
		return contracts.PodMetricsInfo{}, err
	}
	var live podUsage
	if err := a.readUsage(ctx, &live, "namespaces", namespace, "pods", podName); err != nil {
		return contracts.PodMetricsInfo{}, err
	}
	used := corev1.ResourceList{}
	for _, c := range live.Containers {
		addResources(used, c.Usage)
	}
	reqs, lims := podResources(p.Spec.Containers)
	return contracts.PodMetricsInfo{
		Usage:     quantities(used),
		Namespace: p.Namespace, PodName: p.Name, Phase: string(p.Status.Phase),
		Requests: reqs, Limits: lims, Containers: extractAllContainers(*p),
	}, nil
}

func (a *ClusterInfoAdapter) DeletePod(ctx context.Context, namespace, podName string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	return a.call(ctx, false, func(c context.Context) error {
		return cs.CoreV1().Pods(namespace).Delete(c, podName, metav1.DeleteOptions{})
	})
}
