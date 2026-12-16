/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONFIGMAP & SECRET METADATA SERVICE (V.3 role 06)

 1. Role:
    - Section 10 ConfigMap CRUD and Secret metadata-only inspection + controlled create/update.
 2. Invariants:
    - Secret values are NEVER returned in any response or recorded in audit entries.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
)

func (s *ClusterInfoService) ListConfigMaps(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.ConfigMapInfo], error) {
	return traceOp(ctx, "ListConfigMaps", func(ctx context.Context) (contracts.ListPage[contracts.ConfigMapInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.ConfigMapInfo]{}, err
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, platform)
		if err != nil {
			return contracts.ListPage[contracts.ConfigMapInfo]{}, err
		}
		return s.ops.ListConfigMaps(ctx, namespaces)
	})
}

func (s *ClusterInfoService) GetConfigMap(ctx context.Context, scope ClusterScope, ref ResourceRef) (contracts.ConfigMapDetail, error) {
	return traceOp(ctx, "GetConfigMap", func(ctx context.Context) (contracts.ConfigMapDetail, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		if _, err := s.scopeForCluster(ctx, scope.TenantID, ref.Namespace, scope.Platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		return s.ops.GetConfigMap(ctx, ref.Namespace, ref.Name)
	})
}

func (s *ClusterInfoService) CreateConfigMap(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateConfigMapRequest, platform bool) (contracts.ConfigMapDetail, error) {
	return traceOp(ctx, "CreateConfigMap", func(ctx context.Context) (contracts.ConfigMapDetail, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		if err := rules.ValidateCreateConfigMap(req); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, req.Namespace, platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		out, err := s.ops.CreateConfigMap(ctx, req, who.DryRun)
		if err == nil {
			s.recordOpsAudit(ctx, who, contracts.AuditActionCreateConfigMap, clusterID+"/"+req.Namespace+"/"+req.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) UpdateConfigMap(ctx context.Context, who CreateActor, target WorkloadTarget, req contracts.UpdateConfigMapRequest, platform bool) (contracts.ConfigMapDetail, error) {
	return traceOp(ctx, "UpdateConfigMap", func(ctx context.Context) (contracts.ConfigMapDetail, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, target.ClusterID, platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, target.Namespace, platform); err != nil {
			return contracts.ConfigMapDetail{}, err
		}
		out, err := s.ops.UpdateConfigMap(ctx, target.Namespace, target.Name, req)
		if err == nil {
			s.recordOpsAudit(ctx, who, contracts.AuditActionUpdateConfigMap, target.ClusterID+"/"+target.Namespace+"/"+target.Name)
		}
		return out, err
	})
}

func (s *ClusterInfoService) DeleteConfigMap(ctx context.Context, who CreateActor, ref ResourceRef, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteConfigMap", func(ctx context.Context) (contracts.DeleteResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, ref.ClusterID, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, ref.Namespace, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeleteConfigMap(ctx, ref.Namespace, ref.Name); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeleteConfigMap, ref.ClusterID+"/"+ref.Namespace+"/"+ref.Name)
		return contracts.DeleteResult{Kind: contracts.KindConfigMap, Namespace: ref.Namespace, Name: ref.Name, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) ListSecrets(ctx context.Context, tenant, clusterID, ns string, platform bool) (contracts.ListPage[contracts.SecretMetadataInfo], error) {
	return traceOp(ctx, "ListSecrets", func(ctx context.Context) (contracts.ListPage[contracts.SecretMetadataInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.SecretMetadataInfo]{}, err
		}
		namespaces, err := s.scopeForCluster(ctx, tenant, ns, platform)
		if err != nil {
			return contracts.ListPage[contracts.SecretMetadataInfo]{}, err
		}
		return s.ops.ListSecrets(ctx, namespaces)
	})
}

func (s *ClusterInfoService) GetSecret(ctx context.Context, scope ClusterScope, ref ResourceRef) (contracts.SecretMetadataInfo, error) {
	return traceOp(ctx, "GetSecret", func(ctx context.Context) (contracts.SecretMetadataInfo, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.SecretMetadataInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, scope.TenantID, ref.Namespace, scope.Platform); err != nil {
			return contracts.SecretMetadataInfo{}, err
		}
		return s.ops.GetSecret(ctx, ref.Namespace, ref.Name)
	})
}

func (s *ClusterInfoService) CreateOrUpdateSecret(ctx context.Context, who CreateActor, clusterID string, req contracts.CreateSecretRequest, platform bool) (contracts.SecretMetadataInfo, error) {
	return traceOp(ctx, "CreateOrUpdateSecret", func(ctx context.Context) (contracts.SecretMetadataInfo, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.SecretMetadataInfo{}, err
		}
		if err := rules.ValidateCreateSecret(&req); err != nil {
			return contracts.SecretMetadataInfo{}, err
		}
		if _, err := s.scopeForCluster(ctx, who.TenantID, req.Namespace, platform); err != nil {
			return contracts.SecretMetadataInfo{}, err
		}
		out, created, err := s.ops.CreateOrUpdateSecret(ctx, req, who.DryRun)
		if err == nil {
			s.recordOpsAudit(ctx, who, contracts.AuditActionUpsertSecret, clusterID+"/"+req.Namespace+"/"+req.Name)
			s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypeSecretUpserted, Aggregate: contracts.EventAggSecret, AggID: clusterID + "/" + req.Namespace + "/" + req.Name, Action: contracts.AuditActionUpsertSecret, ClusterID: clusterID, Extra: map[string]any{"secret": out, "created": created}})
		}
		return out, err
	})
}
