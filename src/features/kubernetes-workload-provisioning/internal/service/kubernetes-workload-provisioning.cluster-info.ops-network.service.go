/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NETWORK & STORAGE OPERATIONS SERVICE (V.3 role 06)

 1. Role:
    - Section 8 (Services CRUD, Ingresses, NetworkPolicies, Endpoints) and Section 9 (StorageClasses, PVs, PVCs).
 2. Invariants:
    - StorageClass provisioner hidden from non-platform callers (CI-11); PVs scoped by tenant claims (CI-18).
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
)

func (s *ClusterInfoService) ListClusterServices(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.ServiceInfo], error) {
	return traceOp(ctx, "ListClusterServices", func(ctx context.Context) (contracts.ListPage[contracts.ServiceInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.ServiceInfo]{}, err
		}
		if !platform {
			return s.Services(ctx, tenant, ns)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, true)
		if err != nil {
			return contracts.ListPage[contracts.ServiceInfo]{}, err
		}
		return s.reader.Services(ctx, namespaces)
	})
}

func (s *ClusterInfoService) GetClusterService(ctx context.Context, scope ClusterScope, ref ResourceRef) (contracts.ServiceInfo, error) {
	return traceOp(ctx, "GetClusterService", func(ctx context.Context) (contracts.ServiceInfo, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, scope.TenantID, ref.Namespace, scope.Platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		return s.ops.GetService(ctx, ref.Namespace, ref.Name)
	})
}

func (s *ClusterInfoService) CreateClusterService(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateServiceRequest, platform bool) (contracts.ServiceInfo, error) {
	return traceOp(ctx, "CreateClusterService", func(ctx context.Context) (contracts.ServiceInfo, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		if err := rules.ValidateCreateService(&req); err != nil {
			return contracts.ServiceInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, req.Namespace, platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		out, err := s.ops.CreateService(ctx, req, who.DryRun)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionCreateService, clusterID+"/"+req.Namespace+"/"+req.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) UpdateClusterService(ctx context.Context, who CreateActor, target WorkloadTarget, req contracts.UpdateServiceRequest, platform bool) (contracts.ServiceInfo, error) {
	return traceOp(ctx, "UpdateClusterService", func(ctx context.Context) (contracts.ServiceInfo, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, target.ClusterID, platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		if req.Type != nil {
			if err := rules.ValidateServiceType(*req.Type); err != nil {
				return contracts.ServiceInfo{}, err
			}
		}
		if len(req.Ports) > 0 {
			if err := rules.ValidateServicePorts(req.Ports); err != nil {
				return contracts.ServiceInfo{}, err
			}
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, target.Namespace, platform); err != nil {
			return contracts.ServiceInfo{}, err
		}
		out, err := s.ops.UpdateService(ctx, target.Namespace, target.Name, req)
		if err == nil {
			s.invalidate(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionUpdateService, target.ClusterID+"/"+target.Namespace+"/"+target.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) DeleteClusterService(ctx context.Context, who CreateActor, ref ResourceRef, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteClusterService", func(ctx context.Context) (contracts.DeleteResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, ref.ClusterID, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, ref.Namespace, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeleteService(ctx, ref.Namespace, ref.Name); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.invalidate(who.TenantID)
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeleteService, ref.ClusterID+"/"+ref.Namespace+"/"+ref.Name)
		return contracts.DeleteResult{Kind: contracts.KindService, Namespace: ref.Namespace, Name: ref.Name, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) ListClusterIngresses(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.IngressInfo], error) {
	return traceOp(ctx, "ListClusterIngresses", func(ctx context.Context) (contracts.ListPage[contracts.IngressInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.IngressInfo]{}, err
		}
		if !platform {
			return s.Ingresses(ctx, tenant, ns)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, true)
		if err != nil {
			return contracts.ListPage[contracts.IngressInfo]{}, err
		}
		return s.reader.Ingresses(ctx, namespaces)
	})
}

func (s *ClusterInfoService) GetClusterIngress(ctx context.Context, scope ClusterScope, ref ResourceRef) (contracts.IngressInfo, error) {
	return traceOp(ctx, "GetClusterIngress", func(ctx context.Context) (contracts.IngressInfo, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.IngressInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, scope.TenantID, ref.Namespace, scope.Platform); err != nil {
			return contracts.IngressInfo{}, err
		}
		return s.ops.GetIngress(ctx, ref.Namespace, ref.Name)
	})
}

func (s *ClusterInfoService) ClusterNetworkPolicies(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.NetworkPolicyReport, error) {
	return traceOp(ctx, "ClusterNetworkPolicies", func(ctx context.Context) (contracts.NetworkPolicyReport, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.NetworkPolicyReport{}, err
		}
		if !platform {
			return s.NetworkPolicies(ctx, tenant, ns)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, true)
		if err != nil {
			return contracts.NetworkPolicyReport{}, err
		}
		page, err := s.reader.NetworkPolicies(ctx, namespaces)
		if err != nil {
			return contracts.NetworkPolicyReport{}, err
		}
		return contracts.NetworkPolicyReport{Policies: page.Items, Namespaces: rules.ClusterIsolation(namespaces, page.Items)}, nil
	})
}

func (s *ClusterInfoService) ClusterEndpoints(ctx context.Context, scope ClusterScope, ns, serviceFilter string) (contracts.ListPage[contracts.EndpointInfo], error) {
	return traceOp(ctx, "ClusterEndpoints", func(ctx context.Context) (contracts.ListPage[contracts.EndpointInfo], error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ListPage[contracts.EndpointInfo]{}, err
		}
		namespaces, err := s.scopeForCluster(ctx, scope.TenantID, ns, scope.Platform)
		if err != nil {
			return contracts.ListPage[contracts.EndpointInfo]{}, err
		}
		return s.ops.Endpoints(ctx, namespaces, serviceFilter)
	})
}

func (s *ClusterInfoService) ClusterStorageClasses(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ListPage[contracts.StorageClassInfo], error) {
	return traceOp(ctx, "ClusterStorageClasses", func(ctx context.Context) (contracts.ListPage[contracts.StorageClassInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.StorageClassInfo]{}, err
		}
		return s.StorageClasses(ctx, platform)
	})
}

func (s *ClusterInfoService) ClusterPersistentVolumes(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.PersistentVolumeInfo], error) {
	return traceOp(ctx, "ClusterPersistentVolumes", func(ctx context.Context) (contracts.ListPage[contracts.PersistentVolumeInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.PersistentVolumeInfo]{}, err
		}
		if !platform {
			return s.PersistentVolumes(ctx, tenant, ns)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, true)
		if err != nil {
			return contracts.ListPage[contracts.PersistentVolumeInfo]{}, err
		}
		return s.reader.PersistentVolumes(ctx, namespaces)
	})
}

func (s *ClusterInfoService) ClusterClaims(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.ClaimInfo], error) {
	return traceOp(ctx, "ClusterClaims", func(ctx context.Context) (contracts.ListPage[contracts.ClaimInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.ClaimInfo]{}, err
		}
		if !platform {
			return s.Claims(ctx, tenant, ns)
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, true)
		if err != nil {
			return contracts.ListPage[contracts.ClaimInfo]{}, err
		}
		return s.reader.Claims(ctx, namespaces)
	})
}

func (s *ClusterInfoService) CreateClusterClaim(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateClaimRequest) (contracts.CreateResult, error) {
	return traceOp(ctx, "CreateClusterClaim", func(ctx context.Context) (contracts.CreateResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, false); err != nil {
			return contracts.CreateResult{}, err
		}
		return s.CreateClaim(ctx, who, req)
	})
}

func (s *ClusterInfoService) GetClusterClaim(ctx context.Context, scope ClusterScope, ref ResourceRef) (contracts.ClaimInfo, error) {
	return traceOp(ctx, "GetClusterClaim", func(ctx context.Context) (contracts.ClaimInfo, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ClaimInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, scope.TenantID, ref.Namespace, scope.Platform); err != nil {
			return contracts.ClaimInfo{}, err
		}
		return s.ops.GetClaim(ctx, ref.Namespace, ref.Name)
	})
}

func (s *ClusterInfoService) DeleteClusterClaim(ctx context.Context, who CreateActor, ref ResourceRef, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteClusterClaim", func(ctx context.Context) (contracts.DeleteResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, ref.ClusterID, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, ref.Namespace, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeleteClaim(ctx, ref.Namespace, ref.Name); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.invalidate(who.TenantID)
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeletePVC, ref.ClusterID+"/"+ref.Namespace+"/"+ref.Name)
		return contracts.DeleteResult{Kind: "PersistentVolumeClaim", Namespace: ref.Namespace, Name: ref.Name, Deleted: true}, nil
	})
}
