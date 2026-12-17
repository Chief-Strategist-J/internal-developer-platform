/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> CLUSTER CATALOG BRIDGE (X-03, GO-INT-001)

 1. Role:
    - Bridges kubernetes-workload-provisioning cluster resolution to selfserviceprovisioning.ClusterCatalogBridgeProvider.
 2. Invariants:
    - Fail-closed when provider is nil, erroring, or kill-switched; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
)

const (
	workloadClusterIntegrationID  = "workload-cluster-catalog-bridge"
	defaultWorkloadClusterTimeout = 5 * time.Second
)

type WorkloadClusterCatalogBridge struct {
	provider   func() selfserviceprovisioning.ClusterCatalogBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadClusterCatalogBridge(provider func() selfserviceprovisioning.ClusterCatalogBridgeProvider) *WorkloadClusterCatalogBridge {
	return &WorkloadClusterCatalogBridge{
		provider:   provider,
		hopTimeout: defaultWorkloadClusterTimeout,
	}
}

func (b *WorkloadClusterCatalogBridge) UnregisterCluster(ctx context.Context, clusterID string) error {
	var prov selfserviceprovisioning.ClusterCatalogBridgeProvider
	if b.provider != nil {
		prov = b.provider()
	}
	spec := bridgeCallSpec{
		spanName: "bridge.workload_cluster.unregister", integrationID: workloadClusterIntegrationID,
		operation: "unregister_cluster", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: prov == nil, providerName: "self-service-provisioning",
		attrs: []attribute.KeyValue{attribute.String("cluster.id", clusterID)},
	}
	_, err := runBridgeCall(ctx, spec, struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, prov.UnregisterCluster(callCtx, clusterID)
	})
	return err
}

func (b *WorkloadClusterCatalogBridge) GetRegisteredCluster(ctx context.Context, clusterID string) (*kubernetesworkloadprovisioning.RegisteredCluster, error) {
	var prov selfserviceprovisioning.ClusterCatalogBridgeProvider
	if b.provider != nil {
		prov = b.provider()
	}
	spec := bridgeCallSpec{
		spanName: "bridge.workload_cluster.get_registered", integrationID: workloadClusterIntegrationID,
		operation: "get_registered_cluster", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: prov == nil, providerName: "self-service-provisioning",
		attrs: []attribute.KeyValue{attribute.String("cluster.id", clusterID)},
	}
	return runBridgeCall(ctx, spec, nil, func(callCtx context.Context) (*kubernetesworkloadprovisioning.RegisteredCluster, error) {
		reg, err := prov.GetRegisteredCluster(callCtx, clusterID)
		if err != nil || reg == nil {
			return nil, err
		}
		return &kubernetesworkloadprovisioning.RegisteredCluster{
			ClusterID: reg.ClusterID, ProjectID: reg.ProjectID, Location: reg.Location,
			Status: reg.Status, Version: reg.Version, CreatedAt: reg.CreatedAt, UpdatedAt: reg.UpdatedAt,
		}, nil
	})
}
