/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE MOVE GUARD RULES (V.3 role 08)

 1. Role:
    - Pure capacity arithmetic and the checks a workload must pass before it is pinned to a node (BR-CAP-04).
 2. Invariants:
    - Zero inline comments below this header.
*/
package rules

import (
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"k8s.io/apimachinery/pkg/api/resource"
)

func CPURequestMillis(pods []contracts.PodInfo) int64 {
	var total int64
	for _, p := range pods {
		if p.Phase == "Succeeded" || p.Phase == "Failed" {
			continue
		}
		if q, err := resource.ParseQuantity(p.Requests["cpu"]); err == nil {
			total += q.MilliValue()
		}
	}
	return total
}

func PodBelongsTo(pod contracts.PodInfo, kind, namespace, name string) bool {
	ownerKind, owner, ok := strings.Cut(pod.Owner, "/")
	if !ok || pod.Namespace != namespace {
		return false
	}
	if kind == contracts.WorkloadKindDeployment {
		i := strings.LastIndex(owner, "-")
		return ownerKind == "ReplicaSet" && i > 0 && owner[:i] == name
	}
	return ownerKind == kind && owner == name
}

// shortcut: any NoSchedule or NoExecute taint blocks the move, match tolerations when tolerated pools are needed.
func CheckPinTarget(node contracts.NodeInfo, usedMillis, movingMillis, limitMillis int64) error {
	if !node.Ready || !node.Schedulable {
		return sharedErrors.NewRuleViolationError("CAPACITY_TARGET_UNAVAILABLE", "target node is not ready or not schedulable")
	}
	for _, t := range node.Taints {
		if t.Effect == "NoSchedule" || t.Effect == "NoExecute" {
			return sharedErrors.NewRuleViolationError("CAPACITY_TARGET_TAINTED", "target node has taint "+t.Key)
		}
	}
	ceiling := node.Allocatable.CPUMillis
	if limitMillis > 0 && limitMillis < ceiling {
		ceiling = limitMillis
	}
	if usedMillis+movingMillis > ceiling {
		return sharedErrors.NewRuleViolationError("CAPACITY_EXCEEDED", "the move would put the target node over capacity")
	}
	return nil
}
