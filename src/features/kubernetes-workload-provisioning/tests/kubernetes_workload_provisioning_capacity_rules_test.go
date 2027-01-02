package tests

import (
	"testing"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
)

func TestCapacityMoveGuard(t *testing.T) {
	node := contracts.NodeInfo{Ready: true, Schedulable: true, Allocatable: contracts.ResourceAmounts{CPUMillis: 4000}}
	if err := rules.CheckPinTarget(node, 3000, 1000, 0); err != nil {
		t.Fatalf("a move that exactly fills allocatable must pass: %v", err)
	}
	if err := rules.CheckPinTarget(node, 3000, 1000, 3500); err == nil {
		t.Fatal("a move over the entered limit must be refused")
	}
	pod := contracts.PodInfo{Namespace: "a", Owner: "ReplicaSet/api-docs-7d9f8", Requests: map[string]string{"cpu": "250m"}}
	if !rules.PodBelongsTo(pod, contracts.WorkloadKindDeployment, "a", "api-docs") || rules.PodBelongsTo(pod, contracts.WorkloadKindDeployment, "a", "api") {
		t.Fatal("pod ownership must match the whole deployment name")
	}
	if got := rules.CPURequestMillis([]contracts.PodInfo{pod, {Phase: "Failed", Requests: map[string]string{"cpu": "1"}}}); got != 250 {
		t.Fatalf("finished pods must not count, got %d", got)
	}
}
