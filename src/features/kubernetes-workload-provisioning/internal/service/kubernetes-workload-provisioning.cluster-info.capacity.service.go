/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE CAPACITY SERVICE (V.3 role 06)

 1. Role:
    - Reads and writes person-entered node limits and guards node moves against live cluster state.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ClusterInfoService) WithCapacityPort(limits ports.CapacityLimitPort) *ClusterInfoService {
	s.limits = limits
	return s
}

func (s *ClusterInfoService) capacityStore() error {
	if s.limits == nil {
		return sharedErrors.NewDownstreamUnavailableError("capacity limit store is not configured")
	}
	return nil
}

func (s *ClusterInfoService) ListCapacityLimits(ctx context.Context, tenant, clusterID string, platform bool) (contracts.CapacityLimitList, error) {
	return traceOp(ctx, "ListCapacityLimits", func(ctx context.Context) (contracts.CapacityLimitList, error) {
		var out contracts.CapacityLimitList
		if _, err := s.ensureCluster(ctx, tenant, clusterID, platform); err != nil {
			return out, err
		}
		if err := s.capacityStore(); err != nil {
			return out, err
		}
		items, err := s.limits.ListCapacityLimits(ctx, tenant, clusterID)
		out.Items = items
		return out, err
	})
}

func (s *ClusterInfoService) SetCapacityLimit(ctx context.Context, who CreateActor, clusterID string, limit contracts.CapacityLimit) (contracts.CapacityLimit, error) {
	return traceOp(ctx, "SetCapacityLimit", func(ctx context.Context) (contracts.CapacityLimit, error) {
		if err := s.requireNodePlatform(ctx, who.TenantID, clusterID, limit.NodeName, true); err != nil {
			return limit, err
		}
		if err := s.capacityStore(); err != nil {
			return limit, err
		}
		out, err := s.limits.SetCapacityLimit(ctx, who.TenantID, clusterID, limit)
		if err == nil {
			s.recordOpsAudit(ctx, who, contracts.AuditActionSetCapacityLimit, clusterID+"/"+limit.NodeName)
		}
		return out, err
	})
}

func (s *ClusterInfoService) checkNodeMove(ctx context.Context, tenant string, t WorkloadTarget, node string, platform bool) error {
	if err := checkMovable(t, node, platform); err != nil {
		return err
	}
	detail, err := s.ops.NodeDetail(ctx, node)
	if err != nil {
		return err
	}
	onNode, err := s.ops.NodePods(ctx, node)
	if err != nil {
		return err
	}
	inNamespace, err := s.reader.Pods(ctx, []string{t.Namespace})
	if err != nil {
		return err
	}
	if onNode.Truncated || inNamespace.Truncated {
		return sharedErrors.NewRuleViolationError("CAPACITY_UNKNOWN", "the pod list is incomplete so capacity cannot be verified")
	}
	limit, err := s.nodeLimit(ctx, tenant, t.ClusterID, node)
	if err != nil {
		return err
	}
	return rules.CheckPinTarget(detail.NodeInfo, rules.CPURequestMillis(onNode.Items), rules.CPURequestMillis(movingPods(inNamespace.Items, t, node)), limit)
}

func (s *ClusterInfoService) nodeLimit(ctx context.Context, tenant, clusterID, node string) (int64, error) {
	if err := s.capacityStore(); err != nil {
		return 0, err
	}
	items, err := s.limits.ListCapacityLimits(ctx, tenant, clusterID)
	for _, l := range items {
		if l.NodeName == node {
			return l.CPUMillis, err
		}
	}
	return 0, err
}

func movingPods(pods []contracts.PodInfo, t WorkloadTarget, node string) []contracts.PodInfo {
	var moving []contracts.PodInfo
	for _, p := range pods {
		if p.Node != node && rules.PodBelongsTo(p, t.Kind, t.Namespace, t.Name) {
			moving = append(moving, p)
		}
	}
	return moving
}

func checkMovable(t WorkloadTarget, node string, platform bool) error {
	if !platform {
		return sharedErrors.NewForbiddenError("moving workloads between nodes is restricted to platform operators")
	}
	if t.Kind != contracts.WorkloadKindDeployment && t.Kind != contracts.WorkloadKindStateful {
		return sharedErrors.NewRuleViolationError("CAPACITY_MOVE_UNSUPPORTED", t.Kind+" cannot be moved to a node")
	}
	return rules.ValidateDNSResourceName("nodeName", node)
}
