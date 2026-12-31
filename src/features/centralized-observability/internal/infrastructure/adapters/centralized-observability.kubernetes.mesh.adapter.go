/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH NAMESPACE ADAPTER (V.3 role 11)

  - Lists the namespaces a caller may see: all for a platform principal, otherwise those labelled with the tenant.
  - Without a tenant label key or a cluster client it fails closed.
*/
package adapters

import (
	"context"
	"time"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const vendorKubernetes = "kubernetes"

var _ ports.MeshClusterLookupPort = (*MeshNamespaceAdapter)(nil)

type MeshNamespaceAdapter struct {
	client   kubernetes.Interface
	labelKey string
	timeout  time.Duration
	executor *resilience.ResilienceExecutor
}

func NewMeshNamespaceAdapter(client kubernetes.Interface, labelKey string, opts VendorOptions) *MeshNamespaceAdapter {
	return &MeshNamespaceAdapter{client: client, labelKey: labelKey, timeout: opts.Timeout, executor: newExecutor(opts.Resilience, vendorKubernetes)}
}

func namespaceKind(err error) kernel.PortErrorKind {
	switch {
	case k8serrors.IsForbidden(err), k8serrors.IsUnauthorized(err):
		return kernel.PortErrorCredential
	case k8serrors.IsTooManyRequests(err):
		return kernel.PortErrorThrottled
	case k8serrors.IsBadRequest(err), k8serrors.IsInvalid(err):
		return kernel.PortErrorInvalid
	}
	return kernel.PortErrorUnavailable
}

func (a *MeshNamespaceAdapter) Namespaces(ctx context.Context, tenantID string, platform bool) ([]string, error) {
	if a.client == nil || (!platform && (a.labelKey == "" || tenantID == "")) {
		return nil, portError(kernel.PortErrorUnavailable, "kubernetes namespace lookup is not configured", nil)
	}
	opts := metav1.ListOptions{}
	if !platform {
		opts.LabelSelector = labels.Set{a.labelKey: tenantID}.String()
	}
	var out []string
	err := measured(integrationPrefix+vendorKubernetes, "list_namespaces", func() error {
		return a.executor.Execute(ctx, true, func(ctx context.Context) error {
			return instrument.ClientSpan(ctx, "GET kubernetes namespaces", func(ctx context.Context) (e error) {
				out, e = a.list(ctx, opts)
				return
			})
		})
	})
	return out, err
}

func (a *MeshNamespaceAdapter) list(ctx context.Context, opts metav1.ListOptions) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	list, err := a.client.CoreV1().Namespaces().List(ctx, opts)
	if err != nil {
		return nil, portError(namespaceKind(err), "kubernetes API request failed", err)
	}
	out := make([]string, 0, len(list.Items))
	for _, ns := range list.Items {
		out = append(out, ns.Name)
	}
	return out, nil
}
