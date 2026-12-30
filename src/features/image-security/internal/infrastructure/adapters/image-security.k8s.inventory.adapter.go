/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES RUNTIME INVENTORY ADAPTER (V.3 role 09)

 1. Role:
    - Enumerates running Pods across all container slots via k8s.io/client-go and maps
    each image reference into RuntimeDigestInventoryEntry records.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"internal-developer-platform/src/shared/kernel"
	"strings"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const k8sInventoryIntegrationID = "image-security-k8s-inventory"

type K8sRuntimeInventoryAdapter struct {
	client    kubernetes.Interface
	clusterID string
	disabled  atomic.Bool
}

func (a *K8sRuntimeInventoryAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func NewK8sRuntimeInventoryAdapter(client kubernetes.Interface, clusterID string) *K8sRuntimeInventoryAdapter {
	if clusterID == "" {
		clusterID = "default"
	}
	return &K8sRuntimeInventoryAdapter{client: client, clusterID: clusterID}
}

func extractDigestFromImageRef(ref string) string {
	idx := strings.Index(ref, "@sha256:")
	if idx == -1 {
		return ref
	}
	return strings.TrimPrefix(ref[idx:], "@")
}

// The tag is dropped: the scanner would otherwise treat a tagged name as a local image id.
func extractRepositoryFromImageRef(ref string) string {
	repository, _, found := strings.Cut(ref, "@sha256:")
	if !found {
		return ""
	}
	if tag := strings.LastIndex(repository, ":"); tag > strings.LastIndex(repository, "/") {
		return repository[:tag]
	}
	return repository
}

func (a *K8sRuntimeInventoryAdapter) CollectRunningPodDigests(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
	return instrument.SpanResult(ctx, "image-security.adapter.k8s.collect_pods", a.collectRunningPodDigests)
}

func (a *K8sRuntimeInventoryAdapter) collectRunningPodDigests(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
	start := time.Now()
	if err := a.preflightInventory(ctx, start); err != nil {
		return nil, err
	}
	pods, err := instrument.ClientSpanResult(ctx, "image-security.adapter.k8s.list_pods", func(ctx context.Context) (*corev1.PodList, error) {
		list, listErr := a.client.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
		return list, instrument.FromExternal(listErr)
	})
	if err != nil {
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "unavailable", time.Since(start))
		return nil, err
	}
	observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "success", "", time.Since(start))
	out := make([]contracts.RuntimeDigestInventoryEntry, 0, len(pods.Items))
	for _, pod := range pods.Items {
		out = append(out, a.collectPodEntries(pod)...)
	}
	return out, nil
}

func (a *K8sRuntimeInventoryAdapter) preflightInventory(ctx context.Context, start time.Time) error {
	if a.disabled.Load() {
		err := errors.NewDownstreamUnavailableError(k8sInventoryIntegrationID + " disabled by runtime kill switch")
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "disabled", time.Since(start))
		return err
	}
	if err := resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "budget", time.Since(start))
		return err
	}
	return nil
}

func (a *K8sRuntimeInventoryAdapter) collectPodEntries(pod corev1.Pod) []contracts.RuntimeDigestInventoryEntry {
	tenantID := strings.TrimSpace(pod.Labels[kernel.WorkloadTenantLabelKey])
	if tenantID == "" {
		return nil
	}
	var out []contracts.RuntimeDigestInventoryEntry
	addEntry := func(slot contracts.PodContainerSlot, image string) {
		out = append(out, contracts.RuntimeDigestInventoryEntry{
			TenantID: tenantID, ClusterID: a.clusterID, Namespace: pod.Namespace,
			WorkloadName: pod.Name, Slot: slot, ImageDigest: extractDigestFromImageRef(image),
			ImageRepository: extractRepositoryFromImageRef(image),
		})
	}
	for _, c := range pod.Spec.Containers {
		addEntry(contracts.SlotPrimaryContainer, c.Image)
	}
	for _, c := range pod.Spec.InitContainers {
		addEntry(contracts.SlotInitContainer, c.Image)
	}
	for _, c := range pod.Spec.EphemeralContainers {
		addEntry(contracts.SlotEphemeralDebug, c.Image)
	}
	for _, v := range pod.Spec.Volumes {
		if v.Image != nil && v.Image.Reference != "" {
			addEntry(contracts.SlotImageVolume, v.Image.Reference)
		}
	}
	return out
}
