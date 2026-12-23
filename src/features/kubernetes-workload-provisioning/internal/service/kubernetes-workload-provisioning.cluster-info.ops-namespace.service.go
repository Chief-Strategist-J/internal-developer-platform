/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NAMESPACE OPERATIONS SERVICE (V.3 role 06)

 1. Role:
    - Section 5 namespace create, get, patch, delete, quotas, limits, and events with tenant scoping
    and protected-system-namespace guards.
 2. Invariants:
    - Protected system namespaces can never be deleted or modified.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ClusterInfoService) CreateClusterNamespace(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateNamespaceRequest) (contracts.CreateResult, error) {
	return traceOp(ctx, "CreateClusterNamespace", func(ctx context.Context) (contracts.CreateResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, false); err != nil {
			return contracts.CreateResult{}, err
		}
		who.ClusterID = clusterID
		return s.CreateNamespace(ctx, who, req)
	})
}

func (s *ClusterInfoService) GetClusterNamespace(ctx context.Context, tenant, clusterID, namespace string, platform bool) (contracts.NamespaceInfo, error) {
	return traceOp(ctx, "GetClusterNamespace", func(ctx context.Context) (contracts.NamespaceInfo, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.NamespaceInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, tenant, namespace, platform); err != nil {
			return contracts.NamespaceInfo{}, err
		}
		return s.ops.GetNamespace(ctx, namespace)
	})
}

func (s *ClusterInfoService) UpdateClusterNamespace(ctx context.Context, who CreateActor, ref ResourceRef, ifMatch string, req contracts.UpdateNamespaceRequest) (contracts.NamespaceInfo, error) {
	return traceOp(ctx, "UpdateClusterNamespace", func(ctx context.Context) (contracts.NamespaceInfo, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, ref.ClusterID, false); err != nil {
			return contracts.NamespaceInfo{}, err
		}
		if err := rules.GuardProtectedNamespace(ref.Namespace, s.params); err != nil {
			return contracts.NamespaceInfo{}, err
		}
		if _, err := s.scope(ctx, who.TenantID, ref.Namespace); err != nil {
			return contracts.NamespaceInfo{}, err
		}
		if ifMatch == "" {
			return contracts.NamespaceInfo{}, sharedErrors.NewPreconditionRequiredError("If-Match header is required")
		}
		updated, err := s.ops.UpdateNamespace(ctx, ref.Namespace, req, ifMatch)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionUpdateNS, ref.ClusterID+"/"+ref.Namespace)
		}
		return updated, err
	})
}

func (s *ClusterInfoService) DeleteClusterNamespace(ctx context.Context, who CreateActor, clusterID, namespace string, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteClusterNamespace", func(ctx context.Context) (contracts.DeleteResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := rules.GuardProtectedNamespace(namespace, s.params); err != nil {
			return contracts.DeleteResult{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, namespace, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeleteNamespace(ctx, namespace); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.invalidate(who.TenantID)
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeleteNS, clusterID+"/"+namespace)
		s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeNamespaceDeleted, Aggregate: contracts.EventAggNamespace, AggID: clusterID + "/" + namespace, Action: contracts.AuditActionDeleteNS, ClusterID: clusterID, Extra: map[string]any{"name": namespace}})
		return contracts.DeleteResult{Kind: contracts.KindNamespace, Name: namespace, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) NamespaceQuotas(ctx context.Context, tenant, clusterID, namespace string, platform bool) (contracts.ListPage[contracts.QuotaUsage], error) {
	return traceOp(ctx, "NamespaceQuotas", func(ctx context.Context) (contracts.ListPage[contracts.QuotaUsage], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.QuotaUsage]{}, err
		}
		if _, err := s.scopeForCluster(ctx, tenant, namespace, platform); err != nil {
			return contracts.ListPage[contracts.QuotaUsage]{}, err
		}
		return s.ops.NamespaceQuotas(ctx, namespace)
	})
}

func (s *ClusterInfoService) NamespaceLimits(ctx context.Context, tenant, clusterID, namespace string, platform bool) (contracts.ListPage[contracts.LimitRangeInfo], error) {
	return traceOp(ctx, "NamespaceLimits", func(ctx context.Context) (contracts.ListPage[contracts.LimitRangeInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.LimitRangeInfo]{}, err
		}
		if _, err := s.scopeForCluster(ctx, tenant, namespace, platform); err != nil {
			return contracts.ListPage[contracts.LimitRangeInfo]{}, err
		}
		return s.ops.NamespaceLimits(ctx, namespace)
	})
}

func (s *ClusterInfoService) NamespaceEvents(ctx context.Context, tenant, clusterID, namespace string, platform bool) (contracts.ListPage[contracts.EventInfo], error) {
	return traceOp(ctx, "NamespaceEvents", func(ctx context.Context) (contracts.ListPage[contracts.EventInfo], error) {
		return s.ClusterEvents(ctx, ClusterScope{TenantID: tenant, ClusterID: clusterID, Platform: platform}, namespace, "")
	})
}
