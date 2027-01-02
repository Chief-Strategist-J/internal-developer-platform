/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD OPERATIONS SERVICE (V.3 role 06)

 1. Role:
    - Section 6 workload list, detail, create, update, delete, scale, restart, history, status, and rollback.
 2. Invariants:
    - Enforces cluster and namespace tenant isolation before every read or write.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type WorkloadTarget struct {
	ClusterID string
	Kind      string
	Namespace string
	Name      string
}

func (s *ClusterInfoService) ListClusterWorkloads(ctx context.Context, tenant, clusterID string, q contracts.ListQuery, platform bool) (contracts.ListPage[contracts.WorkloadInfo], error) {
	return traceOp(ctx, "ListClusterWorkloads", func(ctx context.Context) (contracts.ListPage[contracts.WorkloadInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.WorkloadInfo]{}, err
		}
		if q.Kind != "" {
			norm, err := rules.NormalizeWorkloadKind(q.Kind)
			if err != nil {
				return contracts.ListPage[contracts.WorkloadInfo]{}, err
			}
			q.Kind = norm
		}
		if !platform {
			return s.Workloads(ctx, tenant, q)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, q.Namespace, true)
		if err != nil {
			return contracts.ListPage[contracts.WorkloadInfo]{}, err
		}
		page, err := s.reader.Workloads(ctx, namespaces)
		if err != nil || q.Kind == "" {
			return page, err
		}
		return filterWorkloadsByKind(page, q.Kind), nil
	})
}

func filterWorkloadsByKind(page contracts.ListPage[contracts.WorkloadInfo], kind string) contracts.ListPage[contracts.WorkloadInfo] {
	filtered := contracts.ListPage[contracts.WorkloadInfo]{Items: []contracts.WorkloadInfo{}, Truncated: page.Truncated, Partial: page.Partial}
	for _, w := range page.Items {
		if w.Kind == kind {
			filtered.Items = append(filtered.Items, w)
		}
	}
	return filtered
}

func (s *ClusterInfoService) validateWorkloadTarget(ctx context.Context, tenant string, t WorkloadTarget, platform bool) (WorkloadTarget, error) {
	if _, err := s.ensureCluster(ctx, tenant, t.ClusterID, platform); err != nil {
		return t, err
	}
	kind, err := rules.NormalizeWorkloadKind(t.Kind)
	if err != nil {
		return t, err
	}
	t.Kind = kind
	if err := rules.ValidateDNSResourceName("name", t.Name); err != nil {
		return t, err
	}
	if _, err := s.scopeForCluster(ctx, tenant, t.Namespace, platform); err != nil {
		return t, err
	}
	return t, nil
}

func (s *ClusterInfoService) GetClusterWorkload(ctx context.Context, tenant string, t WorkloadTarget, platform bool) (contracts.WorkloadDetail, error) {
	return traceOp(ctx, "GetClusterWorkload", func(ctx context.Context) (contracts.WorkloadDetail, error) {
		norm, err := s.validateWorkloadTarget(ctx, tenant, t, platform)
		if err != nil {
			return contracts.WorkloadDetail{}, err
		}
		return s.ops.GetWorkload(ctx, norm.Kind, norm.Namespace, norm.Name)
	})
}

func (s *ClusterInfoService) CreateClusterWorkload(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateClusterWorkloadRequest, platform bool) (contracts.WorkloadDetail, error) {
	return traceOp(ctx, "CreateClusterWorkload", func(ctx context.Context) (contracts.WorkloadDetail, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.WorkloadDetail{}, err
		}
		if err := rules.ValidateCreateWorkload(&req); err != nil {
			return contracts.WorkloadDetail{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, req.Namespace, platform); err != nil {
			return contracts.WorkloadDetail{}, err
		}
		out, err := s.ops.CreateWorkload(ctx, req, who.DryRun)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionCreateWorkload, clusterID+"/"+req.Namespace+"/"+req.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) UpdateClusterWorkload(ctx context.Context, who CreateActor, t WorkloadTarget, req contracts.UpdateClusterWorkloadRequest, platform bool) (contracts.WorkloadDetail, error) {
	return traceOp(ctx, "UpdateClusterWorkload", func(ctx context.Context) (contracts.WorkloadDetail, error) {
		norm, err := s.validateWorkloadTarget(ctx, who.TenantID, t, platform)
		if err != nil {
			return contracts.WorkloadDetail{}, err
		}
		if req.Replicas != nil && *req.Replicas < 0 {
			return contracts.WorkloadDetail{}, sharedErrors.NewValidationError("replicas must be >= 0").At("replicas")
		}
		if req.NodeName != nil && *req.NodeName != "" {
			if err := s.checkNodeMove(ctx, who.TenantID, norm, *req.NodeName, platform); err != nil {
				return contracts.WorkloadDetail{}, err
			}
		}
		out, err := s.ops.UpdateWorkload(ctx, norm.Kind, norm.Namespace, norm.Name, req)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionUpdateWorkload, norm.ClusterID+"/"+norm.Namespace+"/"+norm.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) DeleteClusterWorkload(ctx context.Context, who CreateActor, t WorkloadTarget, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteClusterWorkload", func(ctx context.Context) (contracts.DeleteResult, error) {
		norm, err := s.validateWorkloadTarget(ctx, who.TenantID, t, platform)
		if err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeleteWorkload(ctx, norm.Kind, norm.Namespace, norm.Name); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.invalidate(who.TenantID)
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeleteWorkload, norm.ClusterID+"/"+norm.Namespace+"/"+norm.Name)
		s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeWorkloadDeleted, Aggregate: contracts.EventAggWorkload, AggID: norm.ClusterID + "/" + norm.Namespace + "/" + norm.Name, Action: contracts.AuditActionDeleteWorkload, ClusterID: norm.ClusterID, Extra: map[string]any{"kind": norm.Kind, "namespace": norm.Namespace, "name": norm.Name}})
		return contracts.DeleteResult{Kind: norm.Kind, Namespace: norm.Namespace, Name: norm.Name, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) ScaleClusterWorkload(ctx context.Context, who CreateActor, t WorkloadTarget, replicas int32, platform bool) (contracts.WorkloadStatusInfo, error) {
	return traceOp(ctx, "ScaleClusterWorkload", func(ctx context.Context) (contracts.WorkloadStatusInfo, error) {
		norm, err := s.validateWorkloadTarget(ctx, who.TenantID, t, platform)
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		if err := rules.ValidateScaleRequest(norm.Kind, replicas); err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		out, err := s.ops.ScaleWorkload(ctx, norm.Kind, norm.Namespace, norm.Name, replicas)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionScaleWorkload, norm.ClusterID+"/"+norm.Namespace+"/"+norm.Name)
			s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeWorkloadScaled, Aggregate: contracts.EventAggWorkload, AggID: norm.ClusterID + "/" + norm.Namespace + "/" + norm.Name, Action: contracts.AuditActionScaleWorkload, ClusterID: norm.ClusterID, Extra: map[string]any{"workload": out, "requestedReplicas": replicas}})
		}
		return out, err
	})
}

func (s *ClusterInfoService) RestartClusterWorkload(ctx context.Context, who CreateActor, t WorkloadTarget, platform bool) (contracts.WorkloadStatusInfo, error) {
	return traceOp(ctx, "RestartClusterWorkload", func(ctx context.Context) (contracts.WorkloadStatusInfo, error) {
		norm, err := s.validateWorkloadTarget(ctx, who.TenantID, t, platform)
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		if err := rules.ValidateRestartableKind(norm.Kind); err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		out, err := s.ops.RestartWorkload(ctx, norm.Kind, norm.Namespace, norm.Name)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionRestartWorkload, norm.ClusterID+"/"+norm.Namespace+"/"+norm.Name)
			s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeWorkloadRestarted, Aggregate: contracts.EventAggWorkload, AggID: norm.ClusterID + "/" + norm.Namespace + "/" + norm.Name, Action: contracts.AuditActionRestartWorkload, ClusterID: norm.ClusterID, Extra: map[string]any{"workload": out}})
		}
		return out, err
	})
}

func (s *ClusterInfoService) ClusterWorkloadHistory(ctx context.Context, tenant string, t WorkloadTarget, platform bool) (contracts.ListPage[contracts.WorkloadRevision], error) {
	return traceOp(ctx, "ClusterWorkloadHistory", func(ctx context.Context) (contracts.ListPage[contracts.WorkloadRevision], error) {
		norm, err := s.validateWorkloadTarget(ctx, tenant, t, platform)
		if err != nil {
			return contracts.ListPage[contracts.WorkloadRevision]{}, err
		}
		return s.ops.WorkloadHistory(ctx, norm.Kind, norm.Namespace, norm.Name)
	})
}

func (s *ClusterInfoService) ClusterWorkloadStatus(ctx context.Context, tenant string, t WorkloadTarget, platform bool) (contracts.WorkloadStatusInfo, error) {
	return traceOp(ctx, "ClusterWorkloadStatus", func(ctx context.Context) (contracts.WorkloadStatusInfo, error) {
		norm, err := s.validateWorkloadTarget(ctx, tenant, t, platform)
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		return s.ops.WorkloadStatus(ctx, norm.Kind, norm.Namespace, norm.Name)
	})
}

func (s *ClusterInfoService) RollbackClusterWorkload(ctx context.Context, who CreateActor, t WorkloadTarget, req contracts.RollbackWorkloadRequest, platform bool) (contracts.WorkloadStatusInfo, error) {
	return traceOp(ctx, "RollbackClusterWorkload", func(ctx context.Context) (contracts.WorkloadStatusInfo, error) {
		norm, err := s.validateWorkloadTarget(ctx, who.TenantID, t, platform)
		if err != nil {
			return contracts.WorkloadStatusInfo{}, err
		}
		out, err := s.ops.RollbackWorkload(ctx, norm.Kind, norm.Namespace, norm.Name, req.Revision)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionRollbackWorkload, norm.ClusterID+"/"+norm.Namespace+"/"+norm.Name)
			s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeWorkloadRolledBack, Aggregate: contracts.EventAggWorkload, AggID: norm.ClusterID + "/" + norm.Namespace + "/" + norm.Name, Action: contracts.AuditActionRollbackWorkload, ClusterID: norm.ClusterID, Extra: map[string]any{"workload": out, "targetRevision": req.Revision}})
		}
		return out, err
	})
}
