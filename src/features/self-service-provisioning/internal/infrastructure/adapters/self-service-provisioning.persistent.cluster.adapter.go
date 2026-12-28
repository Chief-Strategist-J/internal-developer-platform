/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PERSISTENT CLUSTER PROVISIONER ADAPTER (V.3 role 11)

 1. Role:
    - Wraps the GKE provisioner port so every provisioned cluster is stored in the durable registry and every read comes from it.
 2. Invariants:
    - Records survive restarts; a failed registry write fails the provisioning call.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/observability/instrument"
)

type PersistentClusterProvisionerAdapter struct {
	provisioner ports.ClusterCreatorPort
	registry    ports.ClusterRegistryPort
}

func NewPersistentClusterProvisionerAdapter(provisioner ports.ClusterCreatorPort, registry ports.ClusterRegistryPort) *PersistentClusterProvisionerAdapter {
	return &PersistentClusterProvisionerAdapter{provisioner: provisioner, registry: registry}
}

func (a *PersistentClusterProvisionerAdapter) ProvisionCluster(ctx context.Context, spec contracts.ClusterSpec) (*contracts.ClusterRecord, error) {
	rec, err := a.provisioner.ProvisionCluster(ctx, spec)
	if err != nil {
		return nil, err
	}
	if err = a.registry.SaveCluster(ctx, *rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (a *PersistentClusterProvisionerAdapter) GetCluster(ctx context.Context, clusterID string) (*contracts.ClusterRecord, error) {
	return a.registry.GetCluster(ctx, clusterID)
}

func (a *PersistentClusterProvisionerAdapter) UnregisterCluster(ctx context.Context, clusterID string) error {
	return a.registry.UnregisterCluster(ctx, clusterID)
}

func (a *PersistentClusterProvisionerAdapter) ValidatePosture(ctx context.Context, clusterID string) (*contracts.ClusterPostureReport, error) {
	rec, err := a.registry.GetCluster(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	var report contracts.ClusterPostureReport
	err = instrument.SpanWithDepth(ctx, "self_service.rules.cluster_posture", instrument.D3, func(context.Context) error {
		report = cluster.ValidateClusterPosture(rec.Spec)
		return nil
	})
	return &report, err
}
