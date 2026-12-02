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
	"strings"
	"sync/atomic"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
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

func (a *K8sRuntimeInventoryAdapter) CollectRunningPodDigests(ctx context.Context) ([]contracts.RuntimeDigestInventoryEntry, error) {
	start := time.Now()
	if a.disabled.Load() {
		err := errors.NewDownstreamUnavailableError(k8sInventoryIntegrationID + " disabled by runtime kill switch")
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "disabled", time.Since(start))
		return nil, err
	}
	if err := resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "budget", time.Since(start))
		return nil, err
	}
	pods, err := a.client.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "error", "unavailable", time.Since(start))
		return nil, err
	}
	observability.RecordIntegrationCall(k8sInventoryIntegrationID, "collect_pods", "success", "", time.Since(start))
	out := make([]contracts.RuntimeDigestInventoryEntry, 0, len(pods.Items))
	for _, pod := range pods.Items {
		tenantID := pod.Labels["idp.tenant"]
		if tenantID == "" {
			tenantID = "default"
		}
		for _, c := range pod.Spec.Containers {
			out = append(out, contracts.RuntimeDigestInventoryEntry{
				TenantID:     tenantID,
				ClusterID:    a.clusterID,
				Namespace:    pod.Namespace,
				WorkloadName: pod.Name,
				Slot:         contracts.SlotPrimaryContainer,
				ImageDigest:  extractDigestFromImageRef(c.Image),
			})
		}
		for _, c := range pod.Spec.InitContainers {
			out = append(out, contracts.RuntimeDigestInventoryEntry{
				TenantID:     tenantID,
				ClusterID:    a.clusterID,
				Namespace:    pod.Namespace,
				WorkloadName: pod.Name,
				Slot:         contracts.SlotInitContainer,
				ImageDigest:  extractDigestFromImageRef(c.Image),
			})
		}
		for _, c := range pod.Spec.EphemeralContainers {
			out = append(out, contracts.RuntimeDigestInventoryEntry{
				TenantID:     tenantID,
				ClusterID:    a.clusterID,
				Namespace:    pod.Namespace,
				WorkloadName: pod.Name,
				Slot:         contracts.SlotEphemeralDebug,
				ImageDigest:  extractDigestFromImageRef(c.Image),
			})
		}
		for _, v := range pod.Spec.Volumes {
			if v.Image != nil && v.Image.Reference != "" {
				out = append(out, contracts.RuntimeDigestInventoryEntry{
					TenantID:     tenantID,
					ClusterID:    a.clusterID,
					Namespace:    pod.Namespace,
					WorkloadName: pod.Name,
					Slot:         contracts.SlotImageVolume,
					ImageDigest:  extractDigestFromImageRef(v.Image.Reference),
				})
			}
		}
	}
	return out, nil
}
