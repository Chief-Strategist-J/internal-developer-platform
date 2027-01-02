/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD OPERATIONS ADAPTER (V.3 role 11)

 1. Role:
    - Live client-go CRUD, scale, restart, history, status, and rollback for Deployments, StatefulSets,
    DaemonSets, Jobs, and CronJobs (Section 6).
 2. Invariants:
    - Secret env/volume references report names/kinds only, never values.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"
	"maps"
	"sort"
	"strconv"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func (a *ClusterInfoAdapter) GetWorkload(ctx context.Context, kind, namespace, name string) (contracts.WorkloadDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	var detail contracts.WorkloadDetail
	err = a.call(ctx, true, func(c context.Context) error {
		d, e := a.fetchWorkloadDetail(c, cs, contracts.WorkloadInfo{Kind: kind, Namespace: namespace, Name: name})
		detail = d
		return e
	})
	return detail, err
}

func (a *ClusterInfoAdapter) fetchWorkloadDetail(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadDetail, error) {
	switch key.Kind {
	case contracts.WorkloadKindDeployment:
		return a.fetchDeploymentDetail(ctx, cs, key.Namespace, key.Name)
	case contracts.WorkloadKindStateful:
		return a.fetchStatefulDetail(ctx, cs, key.Namespace, key.Name)
	case contracts.WorkloadKindDaemon:
		return a.fetchDaemonDetail(ctx, cs, key.Namespace, key.Name)
	case contracts.WorkloadKindJob, contracts.WorkloadKindCronJob:
		return a.fetchBatchDetail(ctx, cs, key)
	default:
		return contracts.WorkloadDetail{}, sharedErrors.NewValidationError("unsupported workload kind: " + key.Kind)
	}
}

func (a *ClusterInfoAdapter) fetchDeploymentDetail(ctx context.Context, cs kubernetes.Interface, ns, name string) (contracts.WorkloadDetail, error) {
	d, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.deploymentDetail(*d), nil
}

func (a *ClusterInfoAdapter) fetchStatefulDetail(ctx context.Context, cs kubernetes.Interface, ns, name string) (contracts.WorkloadDetail, error) {
	s, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.statefulDetail(*s), nil
}

func (a *ClusterInfoAdapter) fetchDaemonDetail(ctx context.Context, cs kubernetes.Interface, ns, name string) (contracts.WorkloadDetail, error) {
	ds, err := cs.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.daemonDetail(*ds), nil
}

func (a *ClusterInfoAdapter) fetchBatchDetail(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadDetail, error) {
	if key.Kind == contracts.WorkloadKindJob {
		j, err := cs.BatchV1().Jobs(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
		if err != nil {
			return contracts.WorkloadDetail{}, err
		}
		return a.jobDetail(*j), nil
	}
	cj, err := cs.BatchV1().CronJobs(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.cronDetail(*cj), nil
}

func (a *ClusterInfoAdapter) deploymentDetail(d appsv1.Deployment) contracts.WorkloadDetail {
	conds := make([]contracts.WorkloadConditionInfo, 0, len(d.Status.Conditions))
	for _, c := range d.Status.Conditions {
		conds = append(conds, contracts.WorkloadConditionInfo{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	rev, _ := strconv.ParseInt(d.Annotations["deployment.kubernetes.io/revision"], 10, 64)
	return contracts.WorkloadDetail{
		WorkloadInfo: a.workload(contracts.WorkloadKindDeployment, d.ObjectMeta, d.Spec.Template.Spec, replicas(d.Spec.Replicas), d.Status.ReadyReplicas),
		Available:    d.Status.AvailableReplicas, Updated: d.Status.UpdatedReplicas, Strategy: string(d.Spec.Strategy.Type),
		Selector: selectorLabels(d.Spec.Selector), Annotations: a.sanitizeLabels(d.Annotations),
		Conditions: conds, Revision: rev, ResourceVersion: d.ResourceVersion, Paused: d.Spec.Paused,
	}
}

func (a *ClusterInfoAdapter) statefulDetail(s appsv1.StatefulSet) contracts.WorkloadDetail {
	conds := make([]contracts.WorkloadConditionInfo, 0, len(s.Status.Conditions))
	for _, c := range s.Status.Conditions {
		conds = append(conds, contracts.WorkloadConditionInfo{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	return contracts.WorkloadDetail{
		WorkloadInfo: a.workload(contracts.WorkloadKindStateful, s.ObjectMeta, s.Spec.Template.Spec, replicas(s.Spec.Replicas), s.Status.ReadyReplicas),
		Available:    s.Status.AvailableReplicas, Updated: s.Status.UpdatedReplicas, Strategy: string(s.Spec.UpdateStrategy.Type),
		Selector: selectorLabels(s.Spec.Selector), Annotations: a.sanitizeLabels(s.Annotations),
		Conditions: conds, ResourceVersion: s.ResourceVersion,
	}
}

func (a *ClusterInfoAdapter) daemonDetail(ds appsv1.DaemonSet) contracts.WorkloadDetail {
	conds := make([]contracts.WorkloadConditionInfo, 0, len(ds.Status.Conditions))
	for _, c := range ds.Status.Conditions {
		conds = append(conds, contracts.WorkloadConditionInfo{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	return contracts.WorkloadDetail{
		WorkloadInfo: a.workload(contracts.WorkloadKindDaemon, ds.ObjectMeta, ds.Spec.Template.Spec, ds.Status.DesiredNumberScheduled, ds.Status.NumberReady),
		Available:    ds.Status.NumberAvailable, Updated: ds.Status.UpdatedNumberScheduled, Strategy: string(ds.Spec.UpdateStrategy.Type),
		Selector: selectorLabels(ds.Spec.Selector), Annotations: a.sanitizeLabels(ds.Annotations),
		Conditions: conds, ResourceVersion: ds.ResourceVersion,
	}
}

func (a *ClusterInfoAdapter) jobDetail(j batchv1.Job) contracts.WorkloadDetail {
	conds := make([]contracts.WorkloadConditionInfo, 0, len(j.Status.Conditions))
	for _, c := range j.Status.Conditions {
		conds = append(conds, contracts.WorkloadConditionInfo{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	return contracts.WorkloadDetail{
		WorkloadInfo: a.workload(contracts.WorkloadKindJob, j.ObjectMeta, j.Spec.Template.Spec, replicas(j.Spec.Completions), j.Status.Succeeded),
		Selector:     selectorLabels(j.Spec.Selector), Annotations: a.sanitizeLabels(j.Annotations),
		Conditions: conds, ResourceVersion: j.ResourceVersion,
	}
}

func (a *ClusterInfoAdapter) cronDetail(cj batchv1.CronJob) contracts.WorkloadDetail {
	paused := cj.Spec.Suspend != nil && *cj.Spec.Suspend
	return contracts.WorkloadDetail{
		WorkloadInfo: a.workload(contracts.WorkloadKindCronJob, cj.ObjectMeta, cj.Spec.JobTemplate.Spec.Template.Spec, 0, int32(len(cj.Status.Active))),
		Strategy:     cj.Spec.Schedule, Annotations: a.sanitizeLabels(cj.Annotations),
		Conditions: []contracts.WorkloadConditionInfo{}, ResourceVersion: cj.ResourceVersion, Paused: paused,
	}
}

func selectorLabels(sel *metav1.LabelSelector) map[string]string {
	if sel == nil || sel.MatchLabels == nil {
		return map[string]string{}
	}
	return sel.MatchLabels
}

func (a *ClusterInfoAdapter) CreateWorkload(ctx context.Context, req contracts.CreateClusterWorkloadRequest, dryRun bool) (contracts.WorkloadDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	var detail contracts.WorkloadDetail
	err = a.call(ctx, false, func(c context.Context) error {
		d, e := a.applyCreateWorkload(c, cs, req, dryRun)
		detail = d
		return e
	})
	return detail, err
}

func (a *ClusterInfoAdapter) applyCreateWorkload(ctx context.Context, cs kubernetes.Interface, req contracts.CreateClusterWorkloadRequest, dryRun bool) (contracts.WorkloadDetail, error) {
	opts := createOptions(dryRun)
	switch req.Kind {
	case contracts.WorkloadKindDeployment:
		return a.createDeployment(ctx, cs, req, opts)
	case contracts.WorkloadKindStateful:
		return a.createStatefulSet(ctx, cs, req, opts)
	case contracts.WorkloadKindDaemon:
		return a.createDaemonSet(ctx, cs, req, opts)
	case contracts.WorkloadKindJob, contracts.WorkloadKindCronJob:
		return a.createBatchWorkload(ctx, cs, req, opts)
	default:
		return contracts.WorkloadDetail{}, sharedErrors.NewValidationError("unsupported workload kind")
	}
}

func (a *ClusterInfoAdapter) createDeployment(ctx context.Context, cs kubernetes.Interface, req contracts.CreateClusterWorkloadRequest, opts metav1.CreateOptions) (contracts.WorkloadDetail, error) {
	created, err := cs.AppsV1().Deployments(req.Namespace).Create(ctx, buildClusterDeployment(req), opts)
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.deploymentDetail(*created), nil
}

func (a *ClusterInfoAdapter) createStatefulSet(ctx context.Context, cs kubernetes.Interface, req contracts.CreateClusterWorkloadRequest, opts metav1.CreateOptions) (contracts.WorkloadDetail, error) {
	created, err := cs.AppsV1().StatefulSets(req.Namespace).Create(ctx, buildClusterStatefulSet(req), opts)
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.statefulDetail(*created), nil
}

func (a *ClusterInfoAdapter) createDaemonSet(ctx context.Context, cs kubernetes.Interface, req contracts.CreateClusterWorkloadRequest, opts metav1.CreateOptions) (contracts.WorkloadDetail, error) {
	created, err := cs.AppsV1().DaemonSets(req.Namespace).Create(ctx, buildClusterDaemonSet(req), opts)
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.daemonDetail(*created), nil
}

func (a *ClusterInfoAdapter) createBatchWorkload(ctx context.Context, cs kubernetes.Interface, req contracts.CreateClusterWorkloadRequest, opts metav1.CreateOptions) (contracts.WorkloadDetail, error) {
	if req.Kind == contracts.WorkloadKindJob {
		created, err := cs.BatchV1().Jobs(req.Namespace).Create(ctx, buildClusterJob(req), opts)
		if err != nil {
			return contracts.WorkloadDetail{}, err
		}
		return a.jobDetail(*created), nil
	}
	created, err := cs.BatchV1().CronJobs(req.Namespace).Create(ctx, buildClusterCronJob(req), opts)
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.cronDetail(*created), nil
}

func buildWorkloadPodTemplate(req contracts.CreateClusterWorkloadRequest) corev1.PodTemplateSpec {
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	cname := req.ContainerName
	if cname == "" {
		cname = req.Name
	}
	nonRoot, allowEsc := true, false
	c := corev1.Container{
		Name: cname, Image: req.Image, Command: req.Command, Args: req.Args, Env: buildContainerEnv(req.Env),
		Resources: buildContainerResources(req),
		SecurityContext: &corev1.SecurityContext{
			RunAsNonRoot: &nonRoot, AllowPrivilegeEscalation: &allowEsc,
			Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{constants.DefaultCapabilityDropAll}},
		},
	}
	if req.Port > 0 {
		c.Ports = []corev1.ContainerPort{{ContainerPort: req.Port}}
	}
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: lbls},
		Spec:       corev1.PodSpec{SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: &nonRoot}, Containers: []corev1.Container{c}},
	}
}

func mergedWorkloadLabels(name string, extra map[string]string) map[string]string {
	out := map[string]string{constants.LabelAppName: name, contracts.LabelManagedBy: contracts.ManagedByValue}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func buildContainerEnv(refs []contracts.EnvVarRef) []corev1.EnvVar {
	out := make([]corev1.EnvVar, 0, len(refs))
	for _, r := range refs {
		ev := corev1.EnvVar{Name: r.Name, Value: r.Value}
		if r.ConfigMapRef != "" {
			ev.ValueFrom = &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: r.ConfigMapRef}, Key: r.Key}}
		} else if r.SecretRef != "" {
			ev.ValueFrom = &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: r.SecretRef}, Key: r.Key}}
		}
		out = append(out, ev)
	}
	return out
}

func buildContainerResources(req contracts.CreateClusterWorkloadRequest) corev1.ResourceRequirements {
	reqs, lims := corev1.ResourceList{}, corev1.ResourceList{}
	assignQty(reqs, corev1.ResourceCPU, req.CPURequest)
	assignQty(reqs, corev1.ResourceMemory, req.MemoryRequest)
	assignQty(lims, corev1.ResourceCPU, req.CPULimit)
	assignQty(lims, corev1.ResourceMemory, req.MemoryLimit)
	return corev1.ResourceRequirements{Requests: reqs, Limits: lims}
}

func assignQty(list corev1.ResourceList, key corev1.ResourceName, raw string) {
	if raw == "" {
		return
	}
	if q, err := resource.ParseQuantity(raw); err == nil {
		list[key] = q
	}
}

func buildClusterDeployment(req contracts.CreateClusterWorkloadRequest) *appsv1.Deployment {
	rep := max(int32(1), req.Replicas)
	if req.Replicas == 0 {
		rep = 0
	}
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls, Annotations: req.Annotations},
		Spec: appsv1.DeploymentSpec{
			Replicas: &rep,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{constants.LabelAppName: req.Name}},
			Template: buildWorkloadPodTemplate(req),
		},
	}
}

func buildClusterStatefulSet(req contracts.CreateClusterWorkloadRequest) *appsv1.StatefulSet {
	rep := max(int32(1), req.Replicas)
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls, Annotations: req.Annotations},
		Spec: appsv1.StatefulSetSpec{
			Replicas: &rep, ServiceName: req.Name,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{constants.LabelAppName: req.Name}},
			Template: buildWorkloadPodTemplate(req),
		},
	}
}

func buildClusterDaemonSet(req contracts.CreateClusterWorkloadRequest) *appsv1.DaemonSet {
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	return &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls, Annotations: req.Annotations},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{constants.LabelAppName: req.Name}},
			Template: buildWorkloadPodTemplate(req),
		},
	}
}

func buildClusterJob(req contracts.CreateClusterWorkloadRequest) *batchv1.Job {
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	tpl := buildWorkloadPodTemplate(req)
	tpl.Spec.RestartPolicy = corev1.RestartPolicyOnFailure
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls, Annotations: req.Annotations},
		Spec:       batchv1.JobSpec{Template: tpl},
	}
}

func buildClusterCronJob(req contracts.CreateClusterWorkloadRequest) *batchv1.CronJob {
	lbls := mergedWorkloadLabels(req.Name, req.Labels)
	tpl := buildWorkloadPodTemplate(req)
	tpl.Spec.RestartPolicy = corev1.RestartPolicyOnFailure
	return &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: req.Namespace, Labels: lbls, Annotations: req.Annotations},
		Spec:       batchv1.CronJobSpec{Schedule: req.Schedule, JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: tpl}}},
	}
}

func (a *ClusterInfoAdapter) UpdateWorkload(ctx context.Context, kind, namespace, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	var out contracts.WorkloadDetail
	err = a.call(ctx, false, func(c context.Context) error {
		d, e := a.applyUpdateWorkload(c, cs, contracts.WorkloadInfo{Kind: kind, Namespace: namespace, Name: name}, req)
		out = d
		return e
	})
	return out, err
}

func (a *ClusterInfoAdapter) applyUpdateWorkload(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	switch key.Kind {
	case contracts.WorkloadKindDeployment:
		return a.updateDeployment(ctx, cs, key.Namespace, key.Name, req)
	case contracts.WorkloadKindStateful:
		return a.updateStatefulSet(ctx, cs, key.Namespace, key.Name, req)
	case contracts.WorkloadKindDaemon:
		return a.updateDaemonSet(ctx, cs, key.Namespace, key.Name, req)
	case contracts.WorkloadKindCronJob:
		return a.updateCronJob(ctx, cs, key.Namespace, key.Name, req)
	default:
		return contracts.WorkloadDetail{}, sharedErrors.NewRuleViolationError("WORKLOAD_PATCH_UNSUPPORTED", key.Kind+" does not support patching")
	}
}

func (a *ClusterInfoAdapter) updateDeployment(ctx context.Context, cs kubernetes.Interface, ns, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	d, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	patchMetaAndTemplate(&d.ObjectMeta, &d.Spec.Template.Spec, req)
	if req.Replicas != nil {
		d.Spec.Replicas = req.Replicas
	}
	if req.Paused != nil {
		d.Spec.Paused = *req.Paused
	}
	updated, err := cs.AppsV1().Deployments(ns).Update(ctx, d, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.deploymentDetail(*updated), nil
}

func (a *ClusterInfoAdapter) updateStatefulSet(ctx context.Context, cs kubernetes.Interface, ns, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	s, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	patchMetaAndTemplate(&s.ObjectMeta, &s.Spec.Template.Spec, req)
	if req.Replicas != nil {
		s.Spec.Replicas = req.Replicas
	}
	updated, err := cs.AppsV1().StatefulSets(ns).Update(ctx, s, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.statefulDetail(*updated), nil
}

func (a *ClusterInfoAdapter) updateDaemonSet(ctx context.Context, cs kubernetes.Interface, ns, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	ds, err := cs.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	patchMetaAndTemplate(&ds.ObjectMeta, &ds.Spec.Template.Spec, req)
	updated, err := cs.AppsV1().DaemonSets(ns).Update(ctx, ds, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.daemonDetail(*updated), nil
}

func (a *ClusterInfoAdapter) updateCronJob(ctx context.Context, cs kubernetes.Interface, ns, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error) {
	cj, err := cs.BatchV1().CronJobs(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	patchMetaAndTemplate(&cj.ObjectMeta, &cj.Spec.JobTemplate.Spec.Template.Spec, req)
	if req.Suspend != nil {
		cj.Spec.Suspend = req.Suspend
	}
	updated, err := cs.BatchV1().CronJobs(ns).Update(ctx, cj, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadDetail{}, err
	}
	return a.cronDetail(*updated), nil
}

func mergeStrings(into, from map[string]string) map[string]string {
	if len(from) == 0 {
		return into
	}
	if into == nil {
		into = map[string]string{}
	}
	maps.Copy(into, from)
	return into
}

func patchMetaAndTemplate(meta *metav1.ObjectMeta, spec *corev1.PodSpec, req contracts.UpdateClusterWorkloadRequest) {
	meta.Labels = mergeStrings(meta.Labels, req.Labels)
	meta.Annotations = mergeStrings(meta.Annotations, req.Annotations)
	switch {
	case req.NodeName == nil:
	case *req.NodeName == "":
		delete(spec.NodeSelector, corev1.LabelHostname)
	default:
		if spec.NodeSelector == nil {
			spec.NodeSelector = map[string]string{}
		}
		spec.NodeSelector[corev1.LabelHostname] = *req.NodeName
	}
	if len(spec.Containers) == 0 {
		return
	}
	if req.Image != nil && *req.Image != "" {
		spec.Containers[0].Image = *req.Image
	}
	patchContainerResources(&spec.Containers[0].Resources, req)
}

func patchContainerResources(res *corev1.ResourceRequirements, req contracts.UpdateClusterWorkloadRequest) {
	if res.Requests == nil {
		res.Requests = corev1.ResourceList{}
	}
	if res.Limits == nil {
		res.Limits = corev1.ResourceList{}
	}
	if req.CPURequest != nil {
		assignQty(res.Requests, corev1.ResourceCPU, *req.CPURequest)
	}
	if req.MemoryRequest != nil {
		assignQty(res.Requests, corev1.ResourceMemory, *req.MemoryRequest)
	}
	if req.CPULimit != nil {
		assignQty(res.Limits, corev1.ResourceCPU, *req.CPULimit)
	}
	if req.MemoryLimit != nil {
		assignQty(res.Limits, corev1.ResourceMemory, *req.MemoryLimit)
	}
}

func (a *ClusterInfoAdapter) DeleteWorkload(ctx context.Context, kind, namespace, name string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	bg := metav1.DeletePropagationBackground
	opts := metav1.DeleteOptions{PropagationPolicy: &bg}
	return a.call(ctx, false, func(c context.Context) error {
		switch kind {
		case contracts.WorkloadKindDeployment:
			return cs.AppsV1().Deployments(namespace).Delete(c, name, opts)
		case contracts.WorkloadKindStateful:
			return cs.AppsV1().StatefulSets(namespace).Delete(c, name, opts)
		case contracts.WorkloadKindDaemon:
			return cs.AppsV1().DaemonSets(namespace).Delete(c, name, opts)
		case contracts.WorkloadKindJob:
			return cs.BatchV1().Jobs(namespace).Delete(c, name, opts)
		case contracts.WorkloadKindCronJob:
			return cs.BatchV1().CronJobs(namespace).Delete(c, name, opts)
		default:
			return sharedErrors.NewValidationError("unsupported workload kind")
		}
	})
}

func (a *ClusterInfoAdapter) ScaleWorkload(ctx context.Context, kind, namespace, name string, count int32) (contracts.WorkloadStatusInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	var status contracts.WorkloadStatusInfo
	err = a.call(ctx, false, func(c context.Context) error {
		st, e := a.applyScale(c, cs, contracts.WorkloadInfo{Kind: kind, Namespace: namespace, Name: name, Desired: count})
		status = st
		return e
	})
	return status, err
}

func (a *ClusterInfoAdapter) applyScale(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadStatusInfo, error) {
	switch key.Kind {
	case contracts.WorkloadKindDeployment:
		return a.scaleDeployment(ctx, cs, key)
	case contracts.WorkloadKindStateful:
		return a.scaleStatefulSet(ctx, cs, key)
	case contracts.WorkloadKindJob:
		return a.scaleJob(ctx, cs, key)
	default:
		return contracts.WorkloadStatusInfo{}, sharedErrors.NewRuleViolationError("WORKLOAD_NOT_SCALABLE", key.Kind+" cannot be scaled")
	}
}

func (a *ClusterInfoAdapter) scaleDeployment(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadStatusInfo, error) {
	d, err := cs.AppsV1().Deployments(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	rep := key.Desired
	d.Spec.Replicas = &rep
	u, err := cs.AppsV1().Deployments(key.Namespace).Update(ctx, d, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.deploymentDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func (a *ClusterInfoAdapter) scaleStatefulSet(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadStatusInfo, error) {
	s, err := cs.AppsV1().StatefulSets(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	rep := key.Desired
	s.Spec.Replicas = &rep
	u, err := cs.AppsV1().StatefulSets(key.Namespace).Update(ctx, s, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.statefulDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func (a *ClusterInfoAdapter) scaleJob(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadStatusInfo, error) {
	j, err := cs.BatchV1().Jobs(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	rep := key.Desired
	j.Spec.Parallelism = &rep
	u, err := cs.BatchV1().Jobs(key.Namespace).Update(ctx, j, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.jobDetail(*u), u.Generation, 0), nil
}

func (a *ClusterInfoAdapter) RestartWorkload(ctx context.Context, kind, namespace, name string) (contracts.WorkloadStatusInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	var status contracts.WorkloadStatusInfo
	err = a.call(ctx, false, func(c context.Context) error {
		st, e := a.applyRestart(c, cs, contracts.WorkloadInfo{Kind: kind, Namespace: namespace, Name: name})
		status = st
		return e
	})
	return status, err
}

func (a *ClusterInfoAdapter) applyRestart(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo) (contracts.WorkloadStatusInfo, error) {
	stamp := time.Now().UTC().Format(time.RFC3339)
	switch key.Kind {
	case contracts.WorkloadKindDeployment:
		return a.restartDeployment(ctx, cs, key, stamp)
	case contracts.WorkloadKindStateful:
		return a.restartStatefulSet(ctx, cs, key, stamp)
	case contracts.WorkloadKindDaemon:
		return a.restartDaemonSet(ctx, cs, key, stamp)
	default:
		return contracts.WorkloadStatusInfo{}, sharedErrors.NewRuleViolationError("WORKLOAD_NOT_RESTARTABLE", key.Kind+" cannot be restarted")
	}
}

func (a *ClusterInfoAdapter) restartDeployment(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, stamp string) (contracts.WorkloadStatusInfo, error) {
	d, err := cs.AppsV1().Deployments(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	stampRestartAnnotation(&d.Spec.Template.ObjectMeta, stamp)
	u, err := cs.AppsV1().Deployments(key.Namespace).Update(ctx, d, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.deploymentDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func (a *ClusterInfoAdapter) restartStatefulSet(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, stamp string) (contracts.WorkloadStatusInfo, error) {
	s, err := cs.AppsV1().StatefulSets(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	stampRestartAnnotation(&s.Spec.Template.ObjectMeta, stamp)
	u, err := cs.AppsV1().StatefulSets(key.Namespace).Update(ctx, s, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.statefulDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func (a *ClusterInfoAdapter) restartDaemonSet(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, stamp string) (contracts.WorkloadStatusInfo, error) {
	ds, err := cs.AppsV1().DaemonSets(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	stampRestartAnnotation(&ds.Spec.Template.ObjectMeta, stamp)
	u, err := cs.AppsV1().DaemonSets(key.Namespace).Update(ctx, ds, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.daemonDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func stampRestartAnnotation(meta *metav1.ObjectMeta, stamp string) {
	if meta.Annotations == nil {
		meta.Annotations = map[string]string{}
	}
	meta.Annotations["kubectl.kubernetes.io/restartedAt"] = stamp
}

func (a *ClusterInfoAdapter) WorkloadStatus(ctx context.Context, kind, namespace, name string) (contracts.WorkloadStatusInfo, error) {
	detail, err := a.GetWorkload(ctx, kind, namespace, name)
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(detail, 0, 0), nil
}

func statusFromDetail(d contracts.WorkloadDetail, gen, obs int64) contracts.WorkloadStatusInfo {
	if obs == 0 {
		obs = gen
	}
	return contracts.WorkloadStatusInfo{
		Kind: d.Kind, Namespace: d.Namespace, Name: d.Name,
		Desired: d.Desired, Ready: d.Ready, Updated: d.Updated, Available: d.Available,
		ObservedGeneration: obs, Healthy: d.Desired == d.Ready, Conditions: d.Conditions,
	}
}

func (a *ClusterInfoAdapter) WorkloadHistory(ctx context.Context, kind, namespace, name string) (contracts.ListPage[contracts.WorkloadRevision], error) {
	page := contracts.ListPage[contracts.WorkloadRevision]{Items: []contracts.WorkloadRevision{}}
	cs, err := a.clientset()
	if err != nil {
		return page, err
	}
	detail, err := a.GetWorkload(ctx, kind, namespace, name)
	if err != nil {
		return page, err
	}
	err = a.call(ctx, true, func(c context.Context) error {
		items, e := a.fetchWorkloadRevisions(c, cs, detail)
		page.Items = items
		return e
	})
	return page, err
}

func (a *ClusterInfoAdapter) fetchWorkloadRevisions(ctx context.Context, cs kubernetes.Interface, detail contracts.WorkloadDetail) ([]contracts.WorkloadRevision, error) {
	if detail.Kind == contracts.WorkloadKindDeployment {
		list, err := cs.AppsV1().ReplicaSets(detail.Namespace).List(ctx, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
		if err != nil {
			return nil, err
		}
		return deploymentRevisions(detail.Name, detail.Revision, list.Items), nil
	}
	list, err := cs.AppsV1().ControllerRevisions(detail.Namespace).List(ctx, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
	if err != nil {
		return nil, err
	}
	return controllerRevisions(detail.Name, list.Items), nil
}

func deploymentRevisions(deployName string, currentRev int64, items []appsv1.ReplicaSet) []contracts.WorkloadRevision {
	out := []contracts.WorkloadRevision{}
	for _, rs := range items {
		if !ownedByName(rs.OwnerReferences, deployName) {
			continue
		}
		rev, _ := strconv.ParseInt(rs.Annotations["deployment.kubernetes.io/revision"], 10, 64)
		out = append(out, contracts.WorkloadRevision{
			Revision: rev, Name: rs.Name, Images: containerImages(rs.Spec.Template.Spec.Containers),
			Replicas: replicas(rs.Spec.Replicas), Current: currentRev > 0 && rev == currentRev, CreatedAt: rs.CreationTimestamp.Time,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Revision > out[j].Revision })
	return out
}

func controllerRevisions(ownerName string, items []appsv1.ControllerRevision) []contracts.WorkloadRevision {
	out := []contracts.WorkloadRevision{}
	for i, cr := range items {
		if !ownedByName(cr.OwnerReferences, ownerName) {
			continue
		}
		out = append(out, contracts.WorkloadRevision{
			Revision: cr.Revision, Name: cr.Name, Current: i == 0, CreatedAt: cr.CreationTimestamp.Time,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Revision > out[j].Revision })
	return out
}

func ownedByName(refs []metav1.OwnerReference, name string) bool {
	for _, r := range refs {
		if r.Name == name {
			return true
		}
	}
	return false
}

func (a *ClusterInfoAdapter) RollbackWorkload(ctx context.Context, kind, namespace, name string, targetRev *int64) (contracts.WorkloadStatusInfo, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	var out contracts.WorkloadStatusInfo
	err = a.call(ctx, false, func(c context.Context) error {
		st, e := a.applyRollback(c, cs, contracts.WorkloadInfo{Kind: kind, Namespace: namespace, Name: name}, targetRev)
		out = st
		return e
	})
	return out, err
}

func (a *ClusterInfoAdapter) applyRollback(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, targetRev *int64) (contracts.WorkloadStatusInfo, error) {
	if key.Kind == contracts.WorkloadKindDeployment {
		return a.rollbackDeployment(ctx, cs, key.Namespace, key.Name, targetRev)
	}
	if key.Kind == contracts.WorkloadKindStateful || key.Kind == contracts.WorkloadKindDaemon {
		return a.rollbackControllerRevision(ctx, cs, key, targetRev)
	}
	return contracts.WorkloadStatusInfo{}, sharedErrors.NewRuleViolationError("WORKLOAD_ROLLBACK_UNSUPPORTED", key.Kind+" does not support rollback")
}

func (a *ClusterInfoAdapter) rollbackDeployment(ctx context.Context, cs kubernetes.Interface, ns, name string, targetRev *int64) (contracts.WorkloadStatusInfo, error) {
	deploy, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	rsList, err := cs.AppsV1().ReplicaSets(ns).List(ctx, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	curRev, _ := strconv.ParseInt(deploy.Annotations["deployment.kubernetes.io/revision"], 10, 64)
	rs, err := pickRollbackReplicaSet(name, curRev, targetRev, rsList.Items)
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	deploy.Spec.Template = rs.Spec.Template
	u, err := cs.AppsV1().Deployments(ns).Update(ctx, deploy, metav1.UpdateOptions{})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	return statusFromDetail(a.deploymentDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
}

func pickRollbackReplicaSet(name string, curRev int64, targetRev *int64, items []appsv1.ReplicaSet) (appsv1.ReplicaSet, error) {
	type revRS struct {
		rev int64
		rs  appsv1.ReplicaSet
	}
	candidates := []revRS{}
	for _, rs := range items {
		if !ownedByName(rs.OwnerReferences, name) {
			continue
		}
		r, _ := strconv.ParseInt(rs.Annotations["deployment.kubernetes.io/revision"], 10, 64)
		candidates = append(candidates, revRS{rev: r, rs: rs})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].rev > candidates[j].rev })
	for _, c := range candidates {
		if targetRev != nil && c.rev == *targetRev {
			return c.rs, nil
		}
		if targetRev == nil && c.rev < curRev {
			return c.rs, nil
		}
	}
	return appsv1.ReplicaSet{}, sharedErrors.NewRuleViolationError("ROLLBACK_REVISION_NOT_FOUND", "no matching rollback revision found for deployment")
}

func (a *ClusterInfoAdapter) rollbackControllerRevision(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, targetRev *int64) (contracts.WorkloadStatusInfo, error) {
	list, err := cs.AppsV1().ControllerRevisions(key.Namespace).List(ctx, metav1.ListOptions{Limit: int64(a.params.MaxItems)})
	if err != nil {
		return contracts.WorkloadStatusInfo{}, err
	}
	revs := controllerRevisions(key.Name, list.Items)
	if len(revs) < 2 && targetRev == nil {
		return contracts.WorkloadStatusInfo{}, sharedErrors.NewRuleViolationError("ROLLBACK_REVISION_NOT_FOUND", "no prior revision available for rollback")
	}
	picked := findControllerRevision(list.Items, key.Name, targetRev)
	if picked == nil {
		return contracts.WorkloadStatusInfo{}, sharedErrors.NewRuleViolationError("ROLLBACK_REVISION_NOT_FOUND", "requested revision not found")
	}
	return a.applyControllerRevision(ctx, cs, key, picked)
}

func findControllerRevision(items []appsv1.ControllerRevision, owner string, targetRev *int64) *appsv1.ControllerRevision {
	owned := []*appsv1.ControllerRevision{}
	for i := range items {
		if ownedByName(items[i].OwnerReferences, owner) {
			owned = append(owned, &items[i])
		}
	}
	sort.Slice(owned, func(i, j int) bool { return owned[i].Revision > owned[j].Revision })
	for i, cr := range owned {
		if targetRev != nil && cr.Revision == *targetRev {
			return cr
		}
		if targetRev == nil && i == 1 {
			return cr
		}
	}
	return nil
}

func (a *ClusterInfoAdapter) applyControllerRevision(ctx context.Context, cs kubernetes.Interface, key contracts.WorkloadInfo, cr *appsv1.ControllerRevision) (contracts.WorkloadStatusInfo, error) {
	var tpl appsv1.StatefulSet
	if len(cr.Data.Raw) > 0 {
		if err := json.Unmarshal(cr.Data.Raw, &tpl); err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
	}
	if key.Kind == contracts.WorkloadKindStateful {
		s, err := cs.AppsV1().StatefulSets(key.Namespace).Get(ctx, key.Name, metav1.GetOptions{})
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		if len(tpl.Spec.Template.Spec.Containers) > 0 {
			s.Spec.Template = tpl.Spec.Template
		}
		u, err := cs.AppsV1().StatefulSets(key.Namespace).Update(ctx, s, metav1.UpdateOptions{})
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		return statusFromDetail(a.statefulDetail(*u), u.Generation, u.Status.ObservedGeneration), nil
	}
	return a.WorkloadStatus(ctx, key.Kind, key.Namespace, key.Name)
}
