/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER WATCH SERVICE (V.3 role 06)

 1. Role:
    - Scopes a watch exactly like the matching list: the cluster must be the tenant's, and only its namespaces are watched.
 2. Invariants:
    - A platform caller with no namespace watches all namespaces. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type ClusterWatch struct {
	Scope     ClusterScope
	Resource  string
	Namespace string
}

func (s *ClusterInfoService) watchNamespaces(ctx context.Context, w ClusterWatch) ([]string, error) {
	if _, err := s.ensureCluster(ctx, w.Scope.TenantID, w.Scope.ClusterID, w.Scope.Platform); err != nil {
		return nil, err
	}
	if w.Scope.Platform {
		return []string{w.Namespace}, nil
	}
	return s.scope(ctx, w.Scope.TenantID, w.Namespace)
}

func (s *ClusterInfoService) Watch(ctx context.Context, w ClusterWatch, emit func(contracts.WatchEvent) error) error {
	watcher, ok := s.reader.(ports.ClusterWatchPort)
	if !ok {
		return sharedErrors.NewDownstreamUnavailableError("cluster watch is not available")
	}
	namespaces, err := s.watchNamespaces(ctx, w)
	if err != nil {
		return err
	}
	return watcher.Watch(ctx, w.Resource, namespaces, emit)
}

func (s *ClusterInfoService) ClusterNetwork(ctx context.Context, scope ClusterScope) (contracts.ClusterNetwork, error) {
	return traceOp(ctx, "ClusterNetwork", func(ctx context.Context) (contracts.ClusterNetwork, error) {
		if _, err := s.ensureCluster(ctx, scope.TenantID, scope.ClusterID, scope.Platform); err != nil {
			return contracts.ClusterNetwork{}, err
		}
		reader, ok := s.reader.(ports.ClusterNodeNetworkPort)
		if !ok {
			return contracts.ClusterNetwork{}, sharedErrors.NewDownstreamUnavailableError("node network counters are not available")
		}
		out, err := reader.NodeNetworks(ctx)
		out.ClusterID = scope.ClusterID
		return out, err
	})
}
