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
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"

	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/sync/errgroup"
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
	return mapClusterError(instrument.ClientSpan(tctx, contracts.SpanClusterK8sCall, func(c context.Context) error {
		return a.client.Resilience().Execute(c, idempotent, fn)
	}, attribute.Bool(contracts.AttrIdempotent, idempotent)))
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

func (a *ClusterInfoAdapter) each(count int, fn func(i int) error) error {
	var g errgroup.Group
	g.SetLimit(max(1, a.params.ListConcurrency))
	for i := range count {
		g.Go(func() error { return fn(i) })
	}
	return g.Wait()
}

type nsResult[T any] struct {
	items []T
	more  bool
	err   error
}

func fanOut[T any](ctx context.Context, a *ClusterInfoAdapter, namespaces []string, list func(context.Context, string) ([]T, bool, error)) ([]nsResult[T], error) {
	res := make([]nsResult[T], len(namespaces))
	err := a.each(len(namespaces), func(i int) error {
		res[i].items, res[i].more, res[i].err = list(ctx, namespaces[i])
		return nil
	})
	return res, err
}

func collect[T any](ctx context.Context, a *ClusterInfoAdapter, namespaces []string, list func(context.Context, string) ([]T, bool, error)) (contracts.ListPage[T], error) {
	return collectBy(ctx, a, namespaces, list, nil)
}

func collectBy[T any](ctx context.Context, a *ClusterInfoAdapter, namespaces []string, list func(context.Context, string) ([]T, bool, error), less func(x, y T) bool) (contracts.ListPage[T], error) {
	page := contracts.ListPage[T]{Items: []T{}}
	res, err := fanOut(ctx, a, namespaces, list)
	if err != nil {
		return page, err
	}
	failed := 0
	for _, r := range res {
		if r.err != nil {
			failed++
			continue
		}
		page.Items = append(page.Items, r.items...)
		page.Truncated = page.Truncated || r.more
	}
	if less != nil {
		sort.SliceStable(page.Items, func(i, j int) bool { return less(page.Items[i], page.Items[j]) })
	}
	if len(page.Items) > a.params.MaxItems {
		page.Items, page.Truncated = page.Items[:a.params.MaxItems], true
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
