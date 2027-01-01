/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR KUBERNETES INVENTORY (V.3 role 06)

 1. Role:
    - Read-only list of cluster deployments with the code details recorded at deploy time.
 2. Invariants:
    - Bounded by timeout and item limit; another tenant's workloads are never returned; fail closed without a client. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"k8s.io/client-go/kubernetes"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"

	"go.opentelemetry.io/otel/attribute"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type KubernetesInventoryAdapter struct {
	client  *k8sclient.KubernetesClient
	timeout time.Duration
	limit   int
}

func NewKubernetesInventoryAdapter(client *k8sclient.KubernetesClient, timeout time.Duration, limit int) *KubernetesInventoryAdapter {
	return &KubernetesInventoryAdapter{client: client, timeout: timeout, limit: limit}
}

func (a *KubernetesInventoryAdapter) ListWorkloads(ctx context.Context, tenantID string) (contracts.WorkloadInventory, error) {
	return instrument.ClientSpanResult(ctx, "k8s.inventory list_workloads", func(ctx context.Context) (contracts.WorkloadInventory, error) {
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID))
		if a.client == nil || tenantID == "" {
			return contracts.WorkloadInventory{}, sharedErrors.NewDownstreamUnavailableError("kubernetes inventory unavailable: fail-closed")
		}
		ctx, cancel := context.WithTimeout(ctx, a.timeout)
		defer cancel()
		var list *appsv1.DeploymentList
		err := a.client.Resilience().Execute(ctx, true, func(opCtx context.Context) (e error) {
			return instrument.ClientSpan(opCtx, "GET kubernetes list_deployments", func(c context.Context) error {
				list, e = a.client.Clientset().AppsV1().Deployments(metav1.NamespaceAll).List(c, metav1.ListOptions{Limit: int64(a.limit)})
				return instrument.FromExternal(e)
			})
		})
		if err != nil {
			return contracts.WorkloadInventory{}, atBoundary(sharedErrors.NewDownstreamUnavailableError("kubernetes inventory could not be read"), err)
		}
		out := contracts.WorkloadInventory{Cluster: a.client.Host(), Workloads: []contracts.Workload{}, Truncated: list.Continue != ""}
		for _, item := range list.Items {
			if owner := item.Labels[tenantLabel]; owner == tenantID {
				out.Workloads = append(out.Workloads, toWorkload(item))
			}
		}
		return out, nil
	})
}

func (a *KubernetesInventoryAdapter) ClusterImages(ctx context.Context) ([]string, bool, error) {
	if a.client == nil {
		return nil, false, sharedErrors.NewDownstreamUnavailableError("kubernetes inventory unavailable: fail-closed")
	}
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	var scan imageScan
	err := a.client.Resilience().Execute(ctx, true, func(opCtx context.Context) error {
		return instrument.ClientSpan(opCtx, "GET kubernetes list_images", func(c context.Context) error {
			scan = imageScan{}
			set, opts := a.client.Clientset(), metav1.ListOptions{Limit: int64(a.limit)}
			for _, step := range []func(context.Context, kubernetes.Interface, metav1.ListOptions) error{
				scan.pods, scan.replicated, scan.scheduled,
			} {
				if err := step(c, set, opts); err != nil {
					return instrument.FromExternal(err)
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, false, atBoundary(sharedErrors.NewDownstreamUnavailableError("kubernetes images could not be read"), err)
	}
	return scan.images, scan.truncated, nil
}

type imageScan struct {
	images    []string
	truncated bool
}

func (s *imageScan) add(spec corev1.PodSpec) {
	for _, container := range append(append([]corev1.Container{}, spec.InitContainers...), spec.Containers...) {
		s.images = append(s.images, container.Image)
	}
}

func (s *imageScan) pods(ctx context.Context, set kubernetes.Interface, opts metav1.ListOptions) error {
	pods, err := set.CoreV1().Pods(metav1.NamespaceAll).List(ctx, opts)
	if err != nil {
		return err
	}
	for _, pod := range pods.Items {
		s.add(pod.Spec)
		for _, status := range append(append([]corev1.ContainerStatus{}, pod.Status.InitContainerStatuses...), pod.Status.ContainerStatuses...) {
			s.images = append(s.images, status.ImageID)
		}
	}
	s.truncated = s.truncated || pods.Continue != ""
	return nil
}

func (s *imageScan) replicated(ctx context.Context, set kubernetes.Interface, opts metav1.ListOptions) error {
	deployments, err := set.AppsV1().Deployments(metav1.NamespaceAll).List(ctx, opts)
	if err != nil {
		return err
	}
	for _, d := range deployments.Items {
		s.add(d.Spec.Template.Spec)
	}
	stateful, err := set.AppsV1().StatefulSets(metav1.NamespaceAll).List(ctx, opts)
	if err != nil {
		return err
	}
	for _, d := range stateful.Items {
		s.add(d.Spec.Template.Spec)
	}
	s.truncated = s.truncated || deployments.Continue != "" || stateful.Continue != ""
	return nil
}

func (s *imageScan) scheduled(ctx context.Context, set kubernetes.Interface, opts metav1.ListOptions) error {
	daemons, err := set.AppsV1().DaemonSets(metav1.NamespaceAll).List(ctx, opts)
	if err != nil {
		return err
	}
	for _, d := range daemons.Items {
		s.add(d.Spec.Template.Spec)
	}
	crons, err := set.BatchV1().CronJobs(metav1.NamespaceAll).List(ctx, opts)
	if err != nil {
		return err
	}
	for _, d := range crons.Items {
		s.add(d.Spec.JobTemplate.Spec.Template.Spec)
	}
	s.truncated = s.truncated || daemons.Continue != "" || crons.Continue != ""
	return nil
}

func toWorkload(d appsv1.Deployment) contracts.Workload {
	out := contracts.Workload{
		Namespace: d.Namespace, Name: d.Name, Ready: d.Status.ReadyReplicas, Managed: d.Labels[tenantLabel] != "",
		RepositoryID: d.Annotations["idp.platform/repository-id"], Ref: d.Annotations["idp.platform/ref"], CommitSHA: d.Annotations["idp.platform/commit-sha"],
	}
	if d.Spec.Replicas != nil {
		out.Desired = *d.Spec.Replicas
	}
	if containers := d.Spec.Template.Spec.Containers; len(containers) > 0 {
		out.Image = containers[0].Image
	}
	return out
}
