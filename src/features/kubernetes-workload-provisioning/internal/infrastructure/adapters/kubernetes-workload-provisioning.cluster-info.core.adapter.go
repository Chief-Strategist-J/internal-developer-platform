/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION ADAPTER CORE (V.3 role 15)

 1. Role:
    - Shared plumbing of the read adapter: bounded calls through the resilience executor,
    per-namespace collection with partial results, label sanitising, error mapping.
 2. Invariants:
    - Reads only; secret and configmap values are never requested.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"sort"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	sharedErrors "internal-developer-platform/src/shared/errors"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes"
)

type ClusterInfoAdapter struct {
	client *k8sclient.KubernetesClient
	params contracts.ClusterInfoParams
}

func NewClusterInfoAdapter(client *k8sclient.KubernetesClient, params contracts.ClusterInfoParams) *ClusterInfoAdapter {
	return &ClusterInfoAdapter{client: client, params: params}
}

func (a *ClusterInfoAdapter) clientset() (kubernetes.Interface, error) {
	if a.client == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("cluster client is not configured")
	}
	return a.client.Clientset(), nil
}

func (a *ClusterInfoAdapter) call(ctx context.Context, idempotent bool, fn func(context.Context) error) error {
	if a.client == nil {
		return sharedErrors.NewDownstreamUnavailableError("cluster client is not configured")
	}
	tctx, cancel := context.WithTimeout(ctx, a.params.Timeout)
	defer cancel()
	return mapClusterError(a.client.Resilience().Execute(tctx, idempotent, fn))
}

func mapClusterError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *sharedErrors.ApplicationError
	switch {
	case errors.As(err, &appErr):
		return appErr
	case k8serrors.IsNotFound(err):
		return sharedErrors.NewNotFoundError("cluster resource not found")
	case k8serrors.IsAlreadyExists(err), k8serrors.IsConflict(err):
		return sharedErrors.NewConflictError("cluster resource already exists")
	case k8serrors.IsInvalid(err), k8serrors.IsBadRequest(err):
		return sharedErrors.NewValidationError("cluster rejected the request as invalid")
	}
	return sharedErrors.NewDownstreamUnavailableError("cluster could not be read")
}

func collect[T any](ctx context.Context, a *ClusterInfoAdapter, namespaces []string, list func(context.Context, string) ([]T, bool, error)) (contracts.ListPage[T], error) {
	page := contracts.ListPage[T]{Items: []T{}}
	failed := 0
	for _, ns := range namespaces {
		if len(page.Items) >= a.params.MaxItems {
			page.Truncated = true
			break
		}
		items, more, err := list(ctx, ns)
		if err != nil {
			failed++
			continue
		}
		page.Items = append(page.Items, items...)
		page.Truncated = page.Truncated || more
	}
	page.Partial = failed > 0
	if failed > 0 && failed == len(namespaces) {
		return page, sharedErrors.NewDownstreamUnavailableError("cluster could not be read")
	}
	return page, nil
}

func (a *ClusterInfoAdapter) trim(items int) bool {
	return items > a.params.MaxItems
}

func (a *ClusterInfoAdapter) sanitizeLabels(in map[string]string) map[string]string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]string{}
	for _, k := range keys {
		if len(out) >= contracts.MaxLabelsShown {
			break
		}
		out[k] = truncate(in[k], a.params.LabelValueMaxLen)
	}
	return out
}

func truncate(value string, max int) string {
	if max > 0 && len(value) > max {
		return value[:max]
	}
	return value
}

func redactAndBound(message string, max int) string {
	return truncate(contracts.EventRedactionPattern.ReplaceAllString(message, contracts.RedactedPlaceholder), max)
}
