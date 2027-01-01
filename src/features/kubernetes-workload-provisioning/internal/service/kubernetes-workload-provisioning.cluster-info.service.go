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

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type clusterCacheEntry struct {
	value   any
	expires time.Time
	used    uint64
}

type clusterMetaState struct {
	DisplayName string
	Description string
	Environment string
	Labels      map[string]string
	Annotations map[string]string
	Version     int64
	Deleted     bool
	UpdatedAt   time.Time
}

type ClusterInfoService struct {
	reader  ports.ClusterReadPort
	writer  ports.ClusterWritePort
	audit   ports.ClusterAuditPort
	ops     ports.ClusterOpsPort
	catalog ports.ClusterCatalogPort
	limits  ports.CapacityLimitPort
	params  contracts.ClusterInfoParams
	now     func() time.Time
	mu      sync.Mutex
	cache   map[string]clusterCacheEntry
	meta    ports.ClusterMetadataPort
	events  interface {
		Emit(ctx context.Context, evt contracts.ClusterEvent) error
	}
	tick   uint64
	flight singleflight.Group
}

func NewClusterInfoService(reader ports.ClusterReadPort, writer ports.ClusterWritePort, audit ports.ClusterAuditPort, params contracts.ClusterInfoParams) *ClusterInfoService {
	svc := &ClusterInfoService{
		reader: reader, writer: writer, audit: audit, params: params,
		cache: map[string]clusterCacheEntry{},
	}
	if ops, ok := reader.(ports.ClusterOpsPort); ok {
		svc.ops = ops
	}
	return svc
}

func (s *ClusterInfoService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Time{}
}

func (s *ClusterInfoService) WithOpsPort(ops ports.ClusterOpsPort) *ClusterInfoService {
	s.ops = ops
	return s
}

func (s *ClusterInfoService) WithMetadataPort(meta ports.ClusterMetadataPort) *ClusterInfoService {
	s.meta = meta
	return s
}

func (s *ClusterInfoService) WithCatalogPort(catalog ports.ClusterCatalogPort) *ClusterInfoService {
	s.catalog = catalog
	return s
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
	if !ok || !s.currentTime().Before(e.expires) {
		return nil, false
	}
	s.tick++
	e.used = s.tick
	s.cache[key] = e
	return e.value, true
}

func (s *ClusterInfoService) cachePut(key string, value any) {
	ttl := s.params.CacheTTL
	if p, ok := value.(interface{ IsPartial() bool }); ok && p.IsPartial() {
		ttl = s.params.PartialCacheTTL
	}
	if ttl <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.cache[key]; !exists {
		s.makeRoom()
	}
	s.tick++
	s.cache[key] = clusterCacheEntry{value: value, expires: s.currentTime().Add(ttl), used: s.tick}
}

func (s *ClusterInfoService) makeRoom() {
	if len(s.cache) < s.params.CacheMaxEntries {
		return
	}
	now, oldestKey, oldest := s.currentTime(), "", ^uint64(0)
	for key, e := range s.cache {
		if !now.Before(e.expires) {
			delete(s.cache, key)
		} else if e.used < oldest {
			oldestKey, oldest = key, e.used
		}
	}
	if len(s.cache) >= s.params.CacheMaxEntries {
		delete(s.cache, oldestKey)
	}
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
	res := <-s.flight.DoChan(key, func() (any, error) {
		if hit, ok := s.cacheGet(key); ok {
			return hit, nil
		}
		value, err := load()
		if err == nil {
			s.cachePut(key, value)
		}
		return value, err
	})
	if value, ok := res.Val.(T); ok {
		return value, res.Err
	}
	var zero T
	return zero, res.Err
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
	return traceOp(ctx, "Namespaces", func(ctx context.Context) (contracts.ListPage[contracts.NamespaceInfo], error) {
		return s.namespaces(ctx, tenant)
	})
}

func (s *ClusterInfoService) namespaces(ctx context.Context, tenant string) (contracts.ListPage[contracts.NamespaceInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.NamespaceInfo]{}, err
	}
	return s.tenantNamespaces(ctx, tenant)
}

func (s *ClusterInfoService) nodePage(ctx context.Context) (contracts.ListPage[contracts.NodeInfo], error) {
	return cached(s, contracts.CacheScopeGlobal+"|"+contracts.CachePartitionNodes, func() (contracts.ListPage[contracts.NodeInfo], error) { return s.reader.Nodes(ctx) })
}

func (s *ClusterInfoService) Nodes(ctx context.Context, platform bool) (contracts.ListPage[contracts.NodeInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.NodeInfo]{}, err
	}
	if !platform {
		return contracts.ListPage[contracts.NodeInfo]{}, sharedErrors.NewForbiddenError("node detail is restricted to platform operators")
	}
	return s.nodePage(ctx)
}

func (s *ClusterInfoService) NodeAggregate(ctx context.Context) (contracts.NodeAggregate, error) {
	if err := s.guard(); err != nil {
		return contracts.NodeAggregate{}, err
	}
	page, err := s.nodePage(ctx)
	if err != nil {
		return contracts.NodeAggregate{}, err
	}
	out := rules.ClusterAggregateNodes(page.Items)
	out.Truncated, out.Partial = page.Truncated, page.Partial
	return out, nil
}

func (s *ClusterInfoService) storageClassPage(ctx context.Context) (contracts.ListPage[contracts.StorageClassInfo], error) {
	return cached(s, contracts.CacheScopeGlobal+"|"+contracts.CachePartitionSC, func() (contracts.ListPage[contracts.StorageClassInfo], error) {
		return s.reader.StorageClasses(ctx)
	})
}

func (s *ClusterInfoService) StorageClasses(ctx context.Context, platform bool) (contracts.ListPage[contracts.StorageClassInfo], error) {
	if err := s.guard(); err != nil {
		return contracts.ListPage[contracts.StorageClassInfo]{}, err
	}
	page, err := s.storageClassPage(ctx)
	if err != nil || platform {
		return page, err
	}
	hidden := page
	hidden.Items = make([]contracts.StorageClassInfo, len(page.Items))
	for i, sc := range page.Items {
		sc.Provisioner = ""
		hidden.Items[i] = sc
	}
	return hidden, nil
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
		return contracts.ListPage[contracts.WorkloadInfo]{}, sharedErrors.NewValidationError("kind is not a known workload kind").At("kind")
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

func (s *ClusterInfoService) Overview(ctx context.Context, tenant string, platform bool) (contracts.ClusterOverview, error) {
	return traceOp(ctx, "Overview", func(ctx context.Context) (contracts.ClusterOverview, error) {
		return s.overview(ctx, tenant, platform)
	})
}

func (s *ClusterInfoService) overview(ctx context.Context, tenant string, platform bool) (contracts.ClusterOverview, error) {
	if err := s.guard(); err != nil {
		return contracts.ClusterOverview{}, err
	}
	identity, idErr := cached(s, contracts.CacheScopeGlobal+"|"+contracts.CachePartitionIdentity, func() (contracts.ClusterIdentity, error) { return s.reader.Identity(ctx) })
	identity.Reachable = identity.Reachable && idErr == nil
	if !platform {
		identity = contracts.ClusterIdentity{Reachable: identity.Reachable}
	}
	out := contracts.ClusterOverview{Identity: identity, Partial: idErr != nil}
	if idErr != nil {
		recovered(ctx, contracts.RecoveryPartialOverview, idErr)
		return out, nil
	}
	nodes, nErr := s.nodePage(ctx)
	pods, pErr := s.Pods(ctx, tenant, "")
	events, eErr := s.Events(ctx, tenant, "")
	namespaces, sErr := s.tenantNamespaces(ctx, tenant)
	for _, partErr := range []error{nErr, pErr, eErr, sErr} {
		recovered(ctx, contracts.RecoveryPartialOverview, partErr)
	}
	out.Health = rules.ClusterSummarize(nodes.Items, pods.Items, events.Items)
	out.Health.NamespacesShown = len(namespaces.Items)
	out.Partial = nErr != nil || pErr != nil || eErr != nil || sErr != nil || nodes.Partial || pods.Partial || events.Partial || namespaces.Partial
	return out, nil
}

func (s *ClusterInfoService) Footprint(ctx context.Context, tenant string, q contracts.FootprintQuery) (contracts.AppFootprint, error) {
	return traceOp(ctx, "Footprint", func(ctx context.Context) (contracts.AppFootprint, error) {
		return s.footprint(ctx, tenant, q)
	})
}

func (s *ClusterInfoService) footprint(ctx context.Context, tenant string, q contracts.FootprintQuery) (contracts.AppFootprint, error) {
	if q.RunID == "" && q.Service == "" {
		return contracts.AppFootprint{}, sharedErrors.NewValidationError("runId or service is required").AtQuery("runId", "service")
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

func kindFor[T any](ctx context.Context, s *ClusterInfoService, r scopedRead, namespaces []string, load func(context.Context, []string) (contracts.ListPage[T], error)) ([]T, error) {
	page, err := cached(s, r.Tenant+"|"+r.Partition+"|"+strings.Join(namespaces, ","), func() (contracts.ListPage[T], error) {
		return load(ctx, namespaces)
	})
	return page.Items, err
}

func (s *ClusterInfoService) footprintSources(ctx context.Context, tenant string, namespaces []string) (rules.FootprintSources, error) {
	var src rules.FootprintSources
	var g errgroup.Group
	read := func(partition string) scopedRead { return scopedRead{Tenant: tenant, Partition: partition} }
	g.Go(func() (err error) {
		src.Pods, err = kindFor(ctx, s, read(contracts.CachePartitionPods), namespaces, s.reader.Pods)
		return err
	})
	g.Go(func() (err error) {
		src.Services, err = kindFor(ctx, s, read(contracts.CachePartitionServices), namespaces, s.reader.Services)
		return err
	})
	g.Go(func() (err error) {
		src.Ingresses, err = kindFor(ctx, s, read(contracts.CachePartitionIngress), namespaces, s.reader.Ingresses)
		return err
	})
	g.Go(func() (err error) {
		src.Claims, err = kindFor(ctx, s, read(contracts.CachePartitionPVC), namespaces, s.reader.Claims)
		return err
	})
	g.Go(func() (err error) {
		src.Autoscalers, err = kindFor(ctx, s, read(contracts.CachePartitionHPA), namespaces, s.reader.Autoscalers)
		return err
	})
	g.Go(func() (err error) {
		src.Events, err = kindFor(ctx, s, read(contracts.CachePartitionEvents), namespaces, s.reader.Events)
		return err
	})
	return src, g.Wait()
}
