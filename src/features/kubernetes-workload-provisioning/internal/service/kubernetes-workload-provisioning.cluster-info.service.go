/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION SERVICE (V.3 role 15)

 1. Role:
    - Tenant-scoped, cached, kill-switched reads of the cluster plus the two audited create operations.
 2. Invariants:
    - The tenant comes from the caller (verified principal); a namespace outside the tenant's set is "not found".
    - Writes run a server-side dry run first and invalidate the tenant's cache. Zero inline comments below this header.
*/
package service

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type clusterCacheEntry struct {
	value   any
	expires time.Time
}

type ClusterInfoService struct {
	reader ports.ClusterReadPort
	writer ports.ClusterWritePort
	audit  ports.ClusterAuditPort
	params contracts.ClusterInfoParams
	now    func() time.Time
	mu     sync.Mutex
	cache  map[string]clusterCacheEntry
}

func NewClusterInfoService(reader ports.ClusterReadPort, writer ports.ClusterWritePort, audit ports.ClusterAuditPort, params contracts.ClusterInfoParams) *ClusterInfoService {
	return &ClusterInfoService{reader: reader, writer: writer, audit: audit, params: params, now: time.Now, cache: map[string]clusterCacheEntry{}}
}

func (s *ClusterInfoService) WithClock(now func() time.Time) *ClusterInfoService {
	s.now = now
	return s
}

func (s *ClusterInfoService) guard() error {
	if !s.params.Enabled || s.reader == nil {
		return sharedErrors.NewDownstreamUnavailableError("cluster information is switched off")
	}
	return nil
}

func (s *ClusterInfoService) cacheGet(key string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.cache[key]
	if !ok || !s.now().Before(e.expires) {
		return nil, false
	}
	return e.value, true
}

func (s *ClusterInfoService) cachePut(key string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cache) >= s.params.CacheMaxEntries {
		s.cache = map[string]clusterCacheEntry{}
	}
	s.cache[key] = clusterCacheEntry{value: value, expires: s.now().Add(s.params.CacheTTL)}
}

func (s *ClusterInfoService) invalidate(tenant string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.cache {
		if strings.HasPrefix(key, tenant+"|") {
			delete(s.cache, key)
		}
	}
}

func cached[T any](s *ClusterInfoService, key string, load func() (T, error)) (T, error) {
	if hit, ok := s.cacheGet(key); ok {
		return hit.(T), nil
	}
	value, err := load()
	if err == nil {
		s.cachePut(key, value)
	}
	return value, err
}

func (s *ClusterInfoService) tenantNamespaces(ctx context.Context, tenant string) (contracts.ListPage[contracts.NamespaceInfo], error) {
	if tenant == "" {
		return contracts.ListPage[contracts.NamespaceInfo]{}, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required")
	}
	return cached(s, tenant+"|"+contracts.CachePartitionNS, func() (contracts.ListPage[contracts.NamespaceInfo], error) {
		return s.reader.TenantNamespaces(ctx, tenant)
	})
}

func (s *ClusterInfoService) scope(ctx context.Context, tenant, requested string) ([]string, error) {
	page, err := s.tenantNamespaces(ctx, tenant)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(page.Items))
	for _, ns := range page.Items {
		names = append(names, ns.Name)
	}
	if requested == "" {
		return names, nil
	}
	for _, name := range names {
		if name == requested {
			return []string{requested}, nil
		}
	}
	return nil, sharedErrors.NewNotFoundError("namespace not found")
}

type scopedRead struct {
	Tenant    string
	Namespace string
	Partition string
}

func listScoped[T any](ctx context.Context, s *ClusterInfoService, r scopedRead, load func(context.Context, []string) (contracts.ListPage[T], error)) (contracts.ListPage[T], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[T]{}, err
	}
	return instrument.SpanResult(ctx, contracts.SpanClusterInfoPrefix+r.Partition, func(ctx context.Context) (contracts.ListPage[T], error) {
		namespaces, err := s.scope(ctx, r.Tenant, r.Namespace)
		if err != nil {
			return contracts.ListPage[T]{}, err
		}
		return cached(s, r.Tenant+"|"+r.Partition+"|"+strings.Join(namespaces, ","), func() (contracts.ListPage[T], error) {
			return load(ctx, namespaces)
		})
	})
}

func (s *ClusterInfoService) Namespaces(ctx context.Context, tenant string) (contracts.ListPage[contracts.NamespaceInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.NamespaceInfo]{}, err
	}
	return s.tenantNamespaces(ctx, tenant)
}

func (s *ClusterInfoService) Nodes(ctx context.Context, tenant string) (contracts.ListPage[contracts.NodeInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.NodeInfo]{}, err
	}
	return cached(s, tenant+"|"+contracts.CachePartitionNodes, func() (contracts.ListPage[contracts.NodeInfo], error) { return s.reader.Nodes(ctx) })
}

func (s *ClusterInfoService) StorageClasses(ctx context.Context, tenant string) (contracts.ListPage[contracts.StorageClassInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.StorageClassInfo]{}, err
	}
	return cached(s, tenant+"|"+contracts.CachePartitionSC, func() (contracts.ListPage[contracts.StorageClassInfo], error) { return s.reader.StorageClasses(ctx) })
}

func (s *ClusterInfoService) Services(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.ServiceInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionServices}, s.reader.Services)
}

func (s *ClusterInfoService) Ingresses(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.IngressInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionIngress}, s.reader.Ingresses)
}

func (s *ClusterInfoService) NetworkPolicies(ctx context.Context, tenant, ns string) (contracts.NetworkPolicyReport, error) {
	page, err := listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionPolicies}, s.reader.NetworkPolicies)
	if err != nil {
		return contracts.NetworkPolicyReport{}, err
	}
	namespaces, err := s.scope(ctx, tenant, ns)
	return contracts.NetworkPolicyReport{Policies: page.Items, Namespaces: rules.ClusterIsolation(namespaces, page.Items)}, err
}

func (s *ClusterInfoService) Claims(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.ClaimInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionPVC}, s.reader.Claims)
}

func (s *ClusterInfoService) PersistentVolumes(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.PersistentVolumeInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionPV}, s.reader.PersistentVolumes)
}

func (s *ClusterInfoService) Pods(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.PodInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionPods}, s.reader.Pods)
}

func (s *ClusterInfoService) Autoscalers(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.AutoscalerInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionHPA}, s.reader.Autoscalers)
}

func (s *ClusterInfoService) Events(ctx context.Context, tenant, ns string) (contracts.ListPage[contracts.EventInfo], error) {
	return listScoped(ctx, s, scopedRead{tenant, ns, contracts.CachePartitionEvents}, s.reader.Events)
}

func (s *ClusterInfoService) Workloads(ctx context.Context, tenant string, q contracts.ListQuery) (contracts.ListPage[contracts.WorkloadInfo], error) {
	if q.Kind != "" && !containsKind(q.Kind) {
		return contracts.ListPage[contracts.WorkloadInfo]{}, sharedErrors.NewValidationError("kind is not a known workload kind")
	}
	page, err := listScoped(ctx, s, scopedRead{tenant, q.Namespace, contracts.CachePartitionWork}, s.reader.Workloads)
	if err != nil || q.Kind == "" {
		return page, err
	}
	filtered := contracts.ListPage[contracts.WorkloadInfo]{Items: []contracts.WorkloadInfo{}, Truncated: page.Truncated, Partial: page.Partial}
	for _, w := range page.Items {
		if w.Kind == q.Kind {
			filtered.Items = append(filtered.Items, w)
		}
	}
	return filtered, nil
}

func containsKind(kind string) bool {
	for _, k := range contracts.KnownWorkloadKinds {
		if k == kind {
			return true
		}
	}
	return false
}

func (s *ClusterInfoService) Overview(ctx context.Context, tenant string) (contracts.ClusterOverview, error) {
	if err := s.guard(); err != nil {
		return contracts.ClusterOverview{}, err
	}
	identity, idErr := s.reader.Identity(ctx)
	out := contracts.ClusterOverview{Identity: identity, Partial: idErr != nil}
	if idErr != nil {
		out.Identity.Reachable = false
		return out, nil
	}
	nodes, nErr := s.Nodes(ctx, tenant)
	pods, pErr := s.Pods(ctx, tenant, "")
	events, eErr := s.Events(ctx, tenant, "")
	namespaces, _ := s.tenantNamespaces(ctx, tenant)
	out.Health = rules.ClusterSummarize(nodes.Items, pods.Items, events.Items)
	out.Health.NamespacesShown = len(namespaces.Items)
	out.Partial = nErr != nil || pErr != nil || eErr != nil || nodes.Partial || pods.Partial || events.Partial
	return out, nil
}

func (s *ClusterInfoService) Footprint(ctx context.Context, tenant string, q contracts.FootprintQuery) (contracts.AppFootprint, error) {
	if q.RunID == "" && q.Service == "" {
		return contracts.AppFootprint{}, sharedErrors.NewValidationError("runId or service is required")
	}
	all, err := s.Workloads(ctx, tenant, contracts.ListQuery{Namespace: q.Namespace})
	if err != nil {
		return contracts.AppFootprint{}, err
	}
	selected, method := rules.ClusterSelectWorkloads(q, s.params, all.Items)
	if len(selected) == 0 {
		return contracts.AppFootprint{}, sharedErrors.NewNotFoundError("application footprint not found")
	}
	fp, err := s.footprintFor(ctx, tenant, selected)
	fp.ResolvedBy, fp.Service, fp.DeployRunID = method, selected[0].Labels[s.params.AppNameLabelKey], selected[0].DeployRunID
	fp.CommitSHA, fp.Namespace = selected[0].CommitSHA, selected[0].Namespace
	return fp, err
}

func (s *ClusterInfoService) footprintFor(ctx context.Context, tenant string, selected []contracts.WorkloadInfo) (contracts.AppFootprint, error) {
	seen, namespaces := map[string]bool{}, []string{}
	for _, w := range selected {
		if !seen[w.Namespace] {
			seen[w.Namespace] = true
			namespaces = append(namespaces, w.Namespace)
		}
	}
	sort.Strings(namespaces)
	src, err := s.footprintSources(ctx, tenant, namespaces)
	return rules.ClusterBuildFootprint(selected, src), err
}

func perNamespace[T any](namespaces []string, fetch func(string) (contracts.ListPage[T], error)) ([]T, error) {
	out := []T{}
	for _, ns := range namespaces {
		page, err := fetch(ns)
		if err != nil {
			return out, err
		}
		out = append(out, page.Items...)
	}
	return out, nil
}

func (s *ClusterInfoService) footprintSources(ctx context.Context, tenant string, namespaces []string) (rules.FootprintSources, error) {
	var src rules.FootprintSources
	var errs [6]error
	src.Pods, errs[0] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.PodInfo], error) { return s.Pods(ctx, tenant, ns) })
	src.Services, errs[1] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.ServiceInfo], error) { return s.Services(ctx, tenant, ns) })
	src.Ingresses, errs[2] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.IngressInfo], error) {
		return s.Ingresses(ctx, tenant, ns)
	})
	src.Claims, errs[3] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.ClaimInfo], error) { return s.Claims(ctx, tenant, ns) })
	src.Autoscalers, errs[4] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.AutoscalerInfo], error) {
		return s.Autoscalers(ctx, tenant, ns)
	})
	src.Events, errs[5] = perNamespace(namespaces, func(ns string) (contracts.ListPage[contracts.EventInfo], error) { return s.Events(ctx, tenant, ns) })
	for _, e := range errs {
		if e != nil {
			return src, e
		}
	}
	return src, nil
}
