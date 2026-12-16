/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POD OPERATIONS SERVICE (V.3 role 06)

 1. Role:
    - Section 7 pod list, detail, containers, logs, events, metrics, delete, and fail-closed exec guard.
 2. Invariants:
    - Pod exec fails closed (403 FORBIDDEN) by default unless explicitly enabled in config.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PodTarget struct {
	ClusterID string
	Namespace string
	PodName   string
}

type PodListFilter struct {
	ClusterID string
	Namespace string
	Node      string
	Phase     string
}

func (s *ClusterInfoService) ListClusterPods(ctx context.Context, tenant string, f PodListFilter, platform bool) (contracts.ListPage[contracts.PodInfo], error) {
	return traceOp(ctx, "ListClusterPods", func(ctx context.Context) (contracts.ListPage[contracts.PodInfo], error) {
		if _, err := s.ensureCluster(ctx, tenant, f.ClusterID, platform); err != nil {
			return contracts.ListPage[contracts.PodInfo]{}, err
		}
		var page contracts.ListPage[contracts.PodInfo]
		var err error
		if !platform {
			page, err = s.Pods(ctx, tenant, f.Namespace)
		} else {
			namespaces, sErr := s.scopeForCluster(ctx, tenant, f.Namespace, true)
			if sErr != nil {
				return contracts.ListPage[contracts.PodInfo]{}, sErr
			}
			page, err = s.reader.Pods(ctx, namespaces)
		}
		if err != nil || (f.Node == "" && f.Phase == "") {
			return page, err
		}
		return filterPods(page, f.Node, f.Phase), nil
	})
}

func filterPods(page contracts.ListPage[contracts.PodInfo], node, phase string) contracts.ListPage[contracts.PodInfo] {
	out := contracts.ListPage[contracts.PodInfo]{Items: []contracts.PodInfo{}, Truncated: page.Truncated, Partial: page.Partial}
	for _, p := range page.Items {
		if node != "" && p.Node != node {
			continue
		}
		if phase != "" && !strings.EqualFold(p.Phase, phase) {
			continue
		}
		out.Items = append(out.Items, p)
	}
	return out
}

func (s *ClusterInfoService) validatePodTarget(ctx context.Context, tenant string, t PodTarget, platform bool) error {
	if _, err := s.ensureCluster(ctx, tenant, t.ClusterID, platform); err != nil {
		return err
	}
	if err := rules.ValidateDNSResourceName("podName", t.PodName); err != nil {
		return err
	}
	_, err := s.scopeForCluster(ctx, tenant, t.Namespace, platform)
	return err
}

func (s *ClusterInfoService) GetClusterPod(ctx context.Context, tenant string, t PodTarget, platform bool) (contracts.PodDetailInfo, error) {
	return traceOp(ctx, "GetClusterPod", func(ctx context.Context) (contracts.PodDetailInfo, error) {
		if err := s.validatePodTarget(ctx, tenant, t, platform); err != nil {
			return contracts.PodDetailInfo{}, err
		}
		return s.ops.GetPod(ctx, t.Namespace, t.PodName)
	})
}

func (s *ClusterInfoService) PodContainers(ctx context.Context, tenant string, t PodTarget, platform bool) (contracts.ListPage[contracts.ContainerInfo], error) {
	return traceOp(ctx, "PodContainers", func(ctx context.Context) (contracts.ListPage[contracts.ContainerInfo], error) {
		if err := s.validatePodTarget(ctx, tenant, t, platform); err != nil {
			return contracts.ListPage[contracts.ContainerInfo]{}, err
		}
		return s.ops.PodContainers(ctx, t.Namespace, t.PodName)
	})
}

func (s *ClusterInfoService) PodLogs(ctx context.Context, tenant string, t PodTarget, q contracts.PodLogsQuery, platform bool) (contracts.PodLogsResponse, error) {
	return traceOp(ctx, "PodLogs", func(ctx context.Context) (contracts.PodLogsResponse, error) {
		if err := s.validatePodTarget(ctx, tenant, t, platform); err != nil {
			return contracts.PodLogsResponse{}, err
		}
		return s.ops.PodLogs(ctx, t.Namespace, t.PodName, q)
	})
}

func (s *ClusterInfoService) PodEvents(ctx context.Context, tenant string, t PodTarget, platform bool) (contracts.ListPage[contracts.EventInfo], error) {
	return traceOp(ctx, "PodEvents", func(ctx context.Context) (contracts.ListPage[contracts.EventInfo], error) {
		if err := s.validatePodTarget(ctx, tenant, t, platform); err != nil {
			return contracts.ListPage[contracts.EventInfo]{}, err
		}
		return s.ops.PodEvents(ctx, t.Namespace, t.PodName)
	})
}

func (s *ClusterInfoService) PodMetrics(ctx context.Context, tenant string, t PodTarget, platform bool) (contracts.PodMetricsInfo, error) {
	return traceOp(ctx, "PodMetrics", func(ctx context.Context) (contracts.PodMetricsInfo, error) {
		if err := s.validatePodTarget(ctx, tenant, t, platform); err != nil {
			return contracts.PodMetricsInfo{}, err
		}
		return s.ops.PodMetrics(ctx, t.Namespace, t.PodName)
	})
}

func (s *ClusterInfoService) DeleteClusterPod(ctx context.Context, who CreateActor, t PodTarget, platform bool) (contracts.DeleteResult, error) {
	return traceOp(ctx, "DeleteClusterPod", func(ctx context.Context) (contracts.DeleteResult, error) {
		if err := s.validatePodTarget(ctx, who.TenantID, t, platform); err != nil {
			return contracts.DeleteResult{}, err
		}
		if err := s.ops.DeletePod(ctx, t.Namespace, t.PodName); err != nil {
			return contracts.DeleteResult{}, err
		}
		s.invalidate(who.TenantID)
		s.recordOpsAudit(ctx, who, contracts.AuditActionDeletePod, t.ClusterID+"/"+t.Namespace+"/"+t.PodName)
		s.emitClusterEvent(ctx, who, eventSpec{Type: contracts.EventTypePodDeleted, Aggregate: contracts.EventAggPod, AggID: t.ClusterID + "/" + t.Namespace + "/" + t.PodName, Action: contracts.AuditActionDeletePod, ClusterID: t.ClusterID, Extra: map[string]any{"namespace": t.Namespace, "podName": t.PodName}})
		return contracts.DeleteResult{Kind: contracts.KindPod, Namespace: t.Namespace, Name: t.PodName, Deleted: true}, nil
	})
}

func (s *ClusterInfoService) ExecPod(ctx context.Context, who CreateActor, t PodTarget, _ contracts.PodExecRequest, platform bool) error {
	return traceOpErr(ctx, "ExecPod", func(ctx context.Context) error {
		if err := s.validatePodTarget(ctx, who.TenantID, t, platform); err != nil {
			return err
		}
		if !s.params.PodExecEnabled || !platform {
			return sharedErrors.NewForbiddenError("pod exec is disabled by platform security policy")
		}
		return sharedErrors.NewForbiddenError("interactive pod exec requires websocket terminal gateway")
	})
}
