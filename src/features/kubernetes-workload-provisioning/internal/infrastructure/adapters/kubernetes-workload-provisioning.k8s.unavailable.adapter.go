/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAIL-CLOSED KUBERNETES CLIENT ADAPTER (V.3 role 11)

 1. Role:
    - Stands in when no real Kubernetes client can be built; every call fails with the contract's 503 dependency-unavailable problem.
 2. Invariants:
    - Never returns fabricated cluster state. Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const msgK8sUnavailable = "kubernetes client is not configured"

type UnavailableK8sClientAdapter struct{}

func NewUnavailableK8sClientAdapter() *UnavailableK8sClientAdapter {
	return &UnavailableK8sClientAdapter{}
}

func (a *UnavailableK8sClientAdapter) ApplyDeployment(context.Context, contracts.WorkloadProvisionCommand, rules.WorkloadMutations) error {
	return sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) ApplyPDB(context.Context, string, string, int) error {
	return sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) GetWorkloadHealth(context.Context, string, string) (contracts.WorkloadStatus, error) {
	return contracts.WorkloadStatus{}, sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) GenerateManifestBundle(context.Context, contracts.WorkloadProvisionCommand, rules.WorkloadMutations) (*contracts.ManifestBundle, error) {
	return nil, sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) GetAppliedManifests(context.Context, string, string) (*contracts.ManifestBundle, error) {
	return nil, sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) GetNamespaceQuota(context.Context, string) (*contracts.ResourceQuotaSpec, error) {
	return nil, sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}

func (a *UnavailableK8sClientAdapter) ObserveWorkloadReadiness(context.Context, string, string, int) (bool, error) {
	return false, sharedErrors.NewDownstreamUnavailableError(msgK8sUnavailable)
}
