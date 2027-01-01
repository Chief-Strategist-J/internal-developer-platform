/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER & NODE OPERATIONS SERVICE (V.3 role 06)

 1. Role:
    - Cluster lifecycle/discovery (Section 3) and node operations (Section 4) with tenant isolation,
    optimistic concurrency (If-Match), cache invalidation, and audit logging.
 2. Invariants:
    - Node detail and node operations require platform scope (CI-11).
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ClusterInfoService) opsGuard() error {
	if err := s.guard(); err != nil {
		return err
	}
	if s.ops == nil {
		return sharedErrors.NewDownstreamUnavailableError("cluster operations adapter is not configured")
	}
	return nil
}

func (s *ClusterInfoService) resolveClusterRecord(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterDetail, error) {
	if tenant == "" {
		return contracts.ClusterDetail{}, sharedErrors.NewUnauthorizedError("authenticated tenant principal is required")
	}
	id, err := rules.ValidateClusterID(clusterID)
	if err != nil {
		return contracts.ClusterDetail{}, err
	}
	if rules.IsActiveLocalClusterID(id) {
		meta, hasMeta, mErr := s.getClusterMeta(ctx, contracts.ClusterOwnerGlobal, id)
		if mErr != nil {
			return contracts.ClusterDetail{}, mErr
		}
		if hasMeta && meta.Deleted {
			return contracts.ClusterDetail{}, sharedErrors.NewNotFoundError("cluster not found: " + id)
		}
		return s.buildLocalClusterDetail(ctx, id, meta, platform), nil
	}
	return s.buildRegisteredClusterDetail(ctx, ClusterScope{TenantID: tenant, ClusterID: id, Platform: platform})
}

func (s *ClusterInfoService) getClusterMeta(ctx context.Context, ownerID, clusterID string) (clusterMetaState, bool, error) {
	if s.meta == nil {
		return clusterMetaState{}, false, nil
	}
	rec, err := s.meta.Get(ctx, ownerID, clusterID)
	if err != nil || rec == nil {
		return clusterMetaState{}, false, err
	}
	return clusterMetaState{
		DisplayName: rec.DisplayName, Description: rec.Description, Environment: rec.Environment,
		Labels: rec.Labels, Annotations: rec.Annotations, Version: rec.Version, Deleted: rec.Deleted, UpdatedAt: rec.UpdatedAt,
	}, true, nil
}

func (s *ClusterInfoService) saveClusterMeta(ctx context.Context, cur contracts.ClusterDetail, next clusterMetaState, evt func(version int64, at time.Time) *contracts.ClusterEvent) (clusterMetaState, error) {
	if s.meta == nil {
		return clusterMetaState{}, sharedErrors.NewDownstreamUnavailableError("cluster metadata store is not configured")
	}
	prev, has, err := s.getClusterMeta(ctx, cur.OwnerID, cur.ID)
	if err != nil {
		return clusterMetaState{}, err
	}
	expected := cur.Version
	if has {
		expected = prev.Version
	}
	rec := contracts.ClusterMetadataRecord{
		OwnerID: cur.OwnerID, ClusterID: cur.ID, DisplayName: next.DisplayName, Description: next.Description,
		Environment: next.Environment, Labels: next.Labels, Annotations: next.Annotations,
		Version: max(cur.Version, expected) + 1, Deleted: next.Deleted, UpdatedAt: s.currentTime().UTC(),
	}
	var ev *contracts.ClusterEvent
	if evt != nil {
		ev = evt(rec.Version, rec.UpdatedAt)
	}
	saved, err := s.meta.Save(ctx, rec, expected, ev)
	if err != nil {
		return clusterMetaState{}, err
	}
	next.Version, next.UpdatedAt = saved.Version, saved.UpdatedAt
	return next, nil
}

type ClusterScope struct {
	TenantID  string
	ClusterID string
	Platform  bool
}

type ResourceRef struct {
	ClusterID string
	Namespace string
	Name      string
}

func (s *ClusterInfoService) buildLocalClusterDetail(ctx context.Context, id string, meta clusterMetaState, platform bool) contracts.ClusterDetail {
	ident, idErr := s.reader.Identity(ctx)
	status := "Ready"
	if idErr != nil || !ident.Reachable {
		status = "Unreachable"
	}
	name := ident.Name
	if name == "" || !platform {
		name = id
	}
	detail := contracts.ClusterDetail{
		ID: id, Name: name, DisplayName: "Active Kubernetes Cluster (" + id + ")", Environment: "default",
		Provider: ident.Provider, ServerVersion: ident.ServerVersion, Platform: ident.Platform,
		Reachable: ident.Reachable && idErr == nil, Status: status,
		Labels: map[string]string{}, Annotations: map[string]string{}, Version: 1, OwnerID: contracts.ClusterOwnerGlobal,
	}
	if !platform {
		detail.ServerVersion, detail.Provider, detail.Platform = "", "", ""
	}
	return mergeClusterMeta(detail, meta, meta.Version > 0 || meta.DisplayName != "")
}

func (s *ClusterInfoService) buildRegisteredClusterDetail(ctx context.Context, scope ClusterScope) (contracts.ClusterDetail, error) {
	if s.catalog == nil {
		return contracts.ClusterDetail{}, sharedErrors.NewNotFoundError("cluster not found: " + scope.ClusterID)
	}
	reg, err := s.catalog.GetRegisteredCluster(ctx, scope.ClusterID)
	if err != nil || reg == nil {
		return contracts.ClusterDetail{}, sharedErrors.NewNotFoundError("cluster not found: " + scope.ClusterID)
	}
	if !scope.Platform && reg.ProjectID != "" && reg.ProjectID != scope.TenantID {
		return contracts.ClusterDetail{}, sharedErrors.NewNotFoundError("cluster not found: " + scope.ClusterID)
	}
	detail := contracts.ClusterDetail{
		ID: reg.ClusterID, Name: reg.ClusterID, DisplayName: reg.ClusterID, Location: reg.Location,
		Provider: "gke", Status: reg.Status, Labels: map[string]string{}, Annotations: map[string]string{},
		Version: max(int64(1), reg.Version), CreatedAt: reg.CreatedAt, UpdatedAt: reg.UpdatedAt,
		OwnerID: firstNonBlank(reg.ProjectID, contracts.ClusterOwnerGlobal),
	}
	meta, hasMeta, err := s.getClusterMeta(ctx, detail.OwnerID, reg.ClusterID)
	if err != nil {
		return contracts.ClusterDetail{}, err
	}
	if hasMeta && meta.Deleted {
		return contracts.ClusterDetail{}, sharedErrors.NewNotFoundError("cluster not found: " + scope.ClusterID)
	}
	if ident, idErr := s.reader.Identity(ctx); idErr == nil && ident.Reachable {
		detail.Reachable, detail.ServerVersion, detail.Platform = true, ident.ServerVersion, ident.Platform
	}
	return mergeClusterMeta(detail, meta, hasMeta), nil
}

func mergeClusterMeta(detail contracts.ClusterDetail, meta clusterMetaState, hasMeta bool) contracts.ClusterDetail {
	if !hasMeta {
		return detail
	}
	if meta.DisplayName != "" {
		detail.DisplayName = meta.DisplayName
	}
	if meta.Description != "" {
		detail.Description = meta.Description
	}
	if meta.Environment != "" {
		detail.Environment = meta.Environment
	}
	if len(meta.Labels) > 0 {
		detail.Labels = copyStringMap(meta.Labels)
	}
	if len(meta.Annotations) > 0 {
		detail.Annotations = copyStringMap(meta.Annotations)
	}
	if meta.Version > detail.Version {
		detail.Version = meta.Version
	}
	if !meta.UpdatedAt.IsZero() {
		detail.UpdatedAt = meta.UpdatedAt
	}
	return detail
}

func (s *ClusterInfoService) ensureCluster(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterDetail, error) {
	tagCluster(ctx, clusterID)
	if err := s.opsGuard(); err != nil {
		return contracts.ClusterDetail{}, err
	}
	return s.resolveClusterRecord(ctx, tenant, clusterID, platform)
}

func (s *ClusterInfoService) GetClusterDetail(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterDetail, error) {
	return traceOp(ctx, "GetClusterDetail", func(ctx context.Context) (contracts.ClusterDetail, error) {
		return s.ensureCluster(ctx, tenant, clusterID, platform)
	})
}

func (s *ClusterInfoService) UpdateClusterMetadata(ctx context.Context, who CreateActor, clusterID, ifMatch string, req contracts.UpdateClusterMetadataRequest) (contracts.ClusterDetail, error) {
	return traceOp(ctx, "UpdateClusterMetadata", func(ctx context.Context) (contracts.ClusterDetail, error) {
		cur, err := s.ensureCluster(ctx, who.TenantID, clusterID, false)
		if err != nil {
			return contracts.ClusterDetail{}, err
		}
		wantVer, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return contracts.ClusterDetail{}, err
		}
		if wantVer != cur.Version {
			return contracts.ClusterDetail{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current cluster version")
		}
		updated, err := s.applyClusterMetaUpdate(ctx, who, cur, req)
		if err != nil {
			return contracts.ClusterDetail{}, err
		}
		s.recordOpsAudit(ctx, who, contracts.AuditActionUpdateClusterMeta, clusterID)
		return updated, nil
	})
}

func (s *ClusterInfoService) applyClusterMetaUpdate(ctx context.Context, who CreateActor, cur contracts.ClusterDetail, req contracts.UpdateClusterMetadataRequest) (contracts.ClusterDetail, error) {
	var next clusterMetaState
	next.DisplayName = pickString(req.DisplayName, cur.DisplayName)
	next.Description = pickString(req.Description, cur.Description)
	next.Environment = pickString(req.Environment, cur.Environment)
	next.Labels = pickStringMap(req.Labels, cur.Labels)
	next.Annotations = pickStringMap(req.Annotations, cur.Annotations)
	evt := func(version int64, at time.Time) *contracts.ClusterEvent {
		st := next
		st.Version, st.UpdatedAt = version, at
		ev := s.buildClusterEvent(ctx, who, eventSpec{
			Type: contracts.EventTypeClusterUpdated, Aggregate: contracts.EventAggCluster, AggID: cur.ID,
			Action: contracts.AuditActionUpdateClusterMeta, ClusterID: cur.ID,
			Extra: map[string]any{"cluster": mergeClusterMeta(cur, st, true), "previousVersion": cur.Version},
		})
		return &ev
	}
	saved, err := s.saveClusterMeta(ctx, cur, next, s.eventIfEnabled(who, evt))
	if err != nil {
		return contracts.ClusterDetail{}, err
	}
	return mergeClusterMeta(cur, saved, true), nil
}

func pickString(in *string, fallback string) string {
	if in != nil {
		return *in
	}
	return fallback
}

func pickStringMap(in, fallback map[string]string) map[string]string {
	if in != nil {
		return copyStringMap(in)
	}
	return copyStringMap(fallback)
}

func (s *ClusterInfoService) DeleteCluster(ctx context.Context, who CreateActor, clusterID, ifMatch string) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteCluster", func(ctx context.Context) (contracts.DeleteResult, error) {
		cur, err := s.ensureCluster(ctx, who.TenantID, clusterID, true)
		if err != nil {
			return contracts.DeleteResult{}, err
		}
		if rules.IsActiveLocalClusterID(cur.ID) {
			return contracts.DeleteResult{}, sharedErrors.NewConflictError("active kubeconfig cluster cannot be unregistered")
		}
		if strings.TrimSpace(ifMatch) != "" {
			wantVer, pErr := rules.ParseIfMatchVersion(ifMatch)
			if pErr != nil {
				return contracts.DeleteResult{}, pErr
			}
			if wantVer != cur.Version {
				return contracts.DeleteResult{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current cluster version")
			}
		}
		if err = s.markClusterDeleted(ctx, who, cur); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeleteCluster, cur.ID)
		return contracts.DeleteResult{Kind: contracts.KindCluster, Name: cur.ID, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) markClusterDeleted(ctx context.Context, who CreateActor, cur contracts.ClusterDetail) error {
	next := clusterMetaState{
		DisplayName: cur.DisplayName, Description: cur.Description, Environment: cur.Environment,
		Labels: cur.Labels, Annotations: cur.Annotations, Deleted: true,
	}
	evt := func(int64, time.Time) *contracts.ClusterEvent {
		ev := s.buildClusterEvent(ctx, who, eventSpec{
			Type: contracts.EventTypeClusterUnregistered, Aggregate: contracts.EventAggCluster, AggID: cur.ID,
			Action: contracts.AuditActionDeleteCluster, ClusterID: cur.ID,
			Extra: map[string]any{"result": contracts.DeleteResult{Kind: contracts.KindCluster, Name: cur.ID, Deleted: true}},
		})
		return &ev
	}
	if s.catalog != nil && !who.DryRun && cur.OwnerID != contracts.ClusterOwnerGlobal {
		if err := s.catalog.UnregisterCluster(ctx, cur.ID); err != nil {
			return err
		}
	}
	_, err := s.saveClusterMeta(ctx, cur, next, s.eventIfEnabled(who, evt))
	return err
}

func (s *ClusterInfoService) eventIfEnabled(who CreateActor, evt func(int64, time.Time) *contracts.ClusterEvent) func(int64, time.Time) *contracts.ClusterEvent {
	if who.DryRun {
		return nil
	}
	return evt
}

func (s *ClusterInfoService) ConnectCluster(ctx context.Context, who CreateActor, clusterID string) (contracts.ClusterConnectResult, error) {
	return traceOp(ctx, "ConnectCluster", func(ctx context.Context) (contracts.ClusterConnectResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, true); err != nil {
			return contracts.ClusterConnectResult{}, err
		}
		return s.ops.Connect(ctx, clusterID)
	})
}

func (s *ClusterInfoService) ClusterHealth(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterHealthReport, error) {
	return traceOp(ctx, "ClusterHealth", func(ctx context.Context) (contracts.ClusterHealthReport, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ClusterHealthReport{}, err
		}
		return s.ops.Health(ctx, clusterID)
	})
}

func (s *ClusterInfoService) ClusterVersion(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterVersionInfo, error) {
	return traceOp(ctx, "ClusterVersion", func(ctx context.Context) (contracts.ClusterVersionInfo, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ClusterVersionInfo{}, err
		}
		return s.ops.Version(ctx, clusterID)
	})
}

func (s *ClusterInfoService) ClusterCapabilities(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ClusterCapabilities, error) {
	return traceOp(ctx, "ClusterCapabilities", func(ctx context.Context) (contracts.ClusterCapabilities, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ClusterCapabilities{}, err
		}
		return s.ops.Capabilities(ctx, clusterID)
	})
}

func (s *ClusterInfoService) ClusterEvents(ctx context.Context, scope ClusterScope, ns, evType string) (contracts.ListPage[contracts.EventInfo], error) {
	return traceOp(ctx, "ClusterEvents", func(ctx context.Context) (contracts.ListPage[contracts.EventInfo], error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ListPage[contracts.EventInfo]{}, err
		}
		namespaces, err := s.scopeForCluster(ctx, scope.TenantID, ns, scope.Platform)
		if err != nil {
			return contracts.ListPage[contracts.EventInfo]{}, err
		}
		page, err := s.reader.Events(ctx, namespaces)
		if err != nil || evType == "" {
			return page, err
		}
		filtered := contracts.ListPage[contracts.EventInfo]{Items: []contracts.EventInfo{}, Truncated: page.Truncated, Partial: page.Partial}
		for _, ev := range page.Items {
			if strings.EqualFold(ev.Type, evType) {
				filtered.Items = append(filtered.Items, ev)
			}
		}
		return filtered, nil
	})
}

func (s *ClusterInfoService) ClusterNodes(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ListPage[contracts.NodeInfo], error) {
	return traceOp(ctx, "ClusterNodes", func(ctx context.Context) (contracts.ListPage[contracts.NodeInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.NodeInfo]{}, err
		}
		return s.Nodes(ctx, platform)
	})
}

func (s *ClusterInfoService) ClusterNodeAggregate(ctx context.Context, tenant, clusterID string) (contracts.NodeAggregate, error) {
	return traceOp(ctx, "ClusterNodeAggregate", func(ctx context.Context) (contracts.NodeAggregate, error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, false); err != nil {
			return contracts.NodeAggregate{}, err
		}
		return s.NodeAggregate(ctx)
	})
}

func (s *ClusterInfoService) ClusterNamespaces(ctx context.Context, tenant, clusterID string, platform bool) (contracts.ListPage[contracts.NamespaceInfo], error) {
	return traceOp(ctx, "ClusterNamespaces", func(ctx context.Context) (contracts.ListPage[contracts.NamespaceInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return contracts.ListPage[contracts.NamespaceInfo]{}, err
		}
		if platform {
			return s.ops.AllNamespaces(ctx)
		}
		return s.Namespaces(ctx, tenant)
	})
}

func (s *ClusterInfoService) RefreshCluster(ctx context.Context, who CreateActor, clusterID string, platform bool) (contracts.ClusterRefreshResult, error) {
	return traceOp(ctx, "RefreshCluster", func(ctx context.Context) (contracts.ClusterRefreshResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, platform); err != nil {
			return contracts.ClusterRefreshResult{}, err
		}
		s.invalidateAllClusterCache(who.TenantID)
		ident, idErr := s.reader.Identity(ctx)
		nodes, _ := s.reader.Nodes(ctx)
		nss, _ := s.ClusterNamespaces(ctx, who.TenantID, clusterID, platform)
		s.recordOpsAudit(ctx, who, contracts.AuditActionRefreshCluster, clusterID)
		return contracts.ClusterRefreshResult{
			ClusterID: clusterID, Reachable: ident.Reachable && idErr == nil,
			ServerVersion: ident.ServerVersion, NodeCount: len(nodes.Items),
			NamespaceCount: len(nss.Items), RefreshedAt: s.currentTime().UTC(),
		}, nil
	})
}

func (s *ClusterInfoService) invalidateAllClusterCache(tenant string) {
	s.invalidate(tenant)
	s.invalidate(contracts.CacheScopeGlobal)
}

func (s *ClusterInfoService) requireNodePlatform(ctx context.Context, tenant, clusterID, nodeName string, platform bool) error {
	if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
		return err
	}
	if !platform {
		return sharedErrors.NewForbiddenError("node detail is restricted to platform operators")
	}
	return rules.ValidateDNSResourceName("nodeName", nodeName)
}

func (s *ClusterInfoService) NodeDetail(ctx context.Context, tenant, clusterID, nodeName string, platform bool) (contracts.NodeDetailInfo, error) {
	return traceOp(ctx, "NodeDetail", func(ctx context.Context) (contracts.NodeDetailInfo, error) {
		if err := s.requireNodePlatform(ctx, tenant, clusterID, nodeName, platform); err != nil {
			return contracts.NodeDetailInfo{}, err
		}
		return s.ops.NodeDetail(ctx, nodeName)
	})
}

func (s *ClusterInfoService) NodePods(ctx context.Context, tenant, clusterID, nodeName string, platform bool) (contracts.ListPage[contracts.PodInfo], error) {
	return traceOp(ctx, "NodePods", func(ctx context.Context) (contracts.ListPage[contracts.PodInfo], error) {
		if err := s.requireNodePlatform(ctx, tenant, clusterID, nodeName, platform); err != nil {
			return contracts.ListPage[contracts.PodInfo]{}, err
		}
		return s.ops.NodePods(ctx, nodeName)
	})
}

func (s *ClusterInfoService) NodeMetrics(ctx context.Context, tenant, clusterID, nodeName string, platform bool) (contracts.NodeMetricsInfo, error) {
	return traceOp(ctx, "NodeMetrics", func(ctx context.Context) (contracts.NodeMetricsInfo, error) {
		if err := s.requireNodePlatform(ctx, tenant, clusterID, nodeName, platform); err != nil {
			return contracts.NodeMetricsInfo{}, err
		}
		return s.ops.NodeMetrics(ctx, nodeName)
	})
}

func (s *ClusterInfoService) NodeEvents(ctx context.Context, tenant, clusterID, nodeName string, platform bool) (contracts.ListPage[contracts.EventInfo], error) {
	return traceOp(ctx, "NodeEvents", func(ctx context.Context) (contracts.ListPage[contracts.EventInfo], error) {
		if err := s.requireNodePlatform(ctx, tenant, clusterID, nodeName, platform); err != nil {
			return contracts.ListPage[contracts.EventInfo]{}, err
		}
		return s.ops.NodeEvents(ctx, nodeName)
	})
}

func (s *ClusterInfoService) SetNodeSchedulable(ctx context.Context, who CreateActor, clusterID, nodeName string, unschedulable bool) (contracts.NodeInfo, error) {
	return traceOp(ctx, "SetNodeSchedulable", func(ctx context.Context) (contracts.NodeInfo, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, true); err != nil {
			return contracts.NodeInfo{}, err
		}
		if err := rules.ValidateDNSResourceName("nodeName", nodeName); err != nil {
			return contracts.NodeInfo{}, err
		}
		out, err := s.ops.CordonNode(ctx, nodeName, unschedulable)
		if err == nil {
			s.invalidate(contracts.CacheScopeGlobal)
			action := contracts.AuditActionUncordonNode
			if unschedulable {
				action = contracts.AuditActionCordonNode
			}
			s.recordOpsAudit(ctx, who, action, clusterID+"/"+nodeName)
			evType := contracts.EventTypeNodeUncordoned
			if unschedulable {
				evType = contracts.EventTypeNodeCordoned
			}
			s.emitClusterEvent(ctx, who, eventSpec{Type: evType, Aggregate: contracts.EventAggNode, AggID: clusterID + "/" + nodeName, Action: action, ClusterID: clusterID, Extra: map[string]any{"node": out}})
		}
		return out, err
	})
}

func (s *ClusterInfoService) DrainNode(ctx context.Context, who CreateActor, clusterID, nodeName string, req contracts.DrainNodeRequest) (contracts.DrainNodeResult, error) {
	return traceOp(ctx, "DrainNode", func(ctx context.Context) (contracts.DrainNodeResult, error) {
		if _, err := s.ensureCluster(ctx, who.TenantID, clusterID, true); err != nil {
			return contracts.DrainNodeResult{}, err
		}
		if err := rules.ValidateDNSResourceName("nodeName", nodeName); err != nil {
			return contracts.DrainNodeResult{}, err
		}
		if req.GracePeriodSeconds != nil && *req.GracePeriodSeconds < 0 {
			return contracts.DrainNodeResult{}, sharedErrors.NewValidationError("gracePeriodSeconds must be 0 or greater").At("gracePeriodSeconds")
		}
		out, err := s.ops.DrainNode(ctx, nodeName, req)
		if err == nil {
			s.invalidateAllClusterCache(who.TenantID)
			s.recordOpsAudit(ctx, who, contracts.AuditActionDrainNode, clusterID+"/"+nodeName)
			s.emitDrainEvent(ctx, who, clusterID, req, out)
		}
		return out, err
	})
}

func (s *ClusterInfoService) scopeForCluster(ctx context.Context, tenant, requested string, platform bool) ([]string, error) {
	tagNamespace(ctx, requested)
	if !platform {
		return s.scope(ctx, tenant, requested)
	}
	if requested != "" {
		return []string{requested}, nil
	}
	page, err := s.ops.AllNamespaces(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(page.Items))
	for _, ns := range page.Items {
		names = append(names, ns.Name)
	}
	return names, nil
}

func (s *ClusterInfoService) recordOpsAudit(ctx context.Context, who CreateActor, action, target string) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, contracts.ClusterAuditEntry{
		TenantID: who.TenantID, ActorID: who.ActorID, Action: action, Target: target, DryRun: who.DryRun, At: s.currentTime(),
	})
}
