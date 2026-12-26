/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH NAMESPACE ADAPTER (V.3 role 11)

 - Lists the namespaces a caller may see: all for a platform principal, otherwise those labelled with the tenant.
 - Without a tenant label key or a cluster client it fails closed.
*/
package adapters

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

var _ ports.MeshClusterLookupPort = (*MeshNamespaceAdapter)(nil)

type MeshNamespaceAdapter struct {
	client   kubernetes.Interface
	labelKey string
	timeout  time.Duration
}

func NewMeshNamespaceAdapter(client kubernetes.Interface, labelKey string, timeout time.Duration) *MeshNamespaceAdapter {
	return &MeshNamespaceAdapter{client: client, labelKey: labelKey, timeout: timeout}
}

func (a *MeshNamespaceAdapter) Namespaces(ctx context.Context, tenantID string, platform bool) ([]string, error) {
	if a.client == nil || (!platform && (a.labelKey == "" || tenantID == "")) {
		return nil, portError(kernel.PortErrorUnavailable, "kubernetes namespace lookup is not configured", nil)
	}
	opts := metav1.ListOptions{}
	if !platform {
		opts.LabelSelector = labels.Set{a.labelKey: tenantID}.String()
	}
	return instrument.ClientSpanResult(ctx, "GET kubernetes namespaces", func(ctx context.Context) ([]string, error) {
		ctx, cancel := context.WithTimeout(ctx, a.timeout)
		defer cancel()
		list, err := a.client.CoreV1().Namespaces().List(ctx, opts)
		if err != nil {
			return nil, portError(kernel.PortErrorUnavailable, "kubernetes API request failed", err)
		}
		out := make([]string, 0, len(list.Items))
		for _, ns := range list.Items {
			out = append(out, ns.Name)
		}
		return out, nil
	})
}
