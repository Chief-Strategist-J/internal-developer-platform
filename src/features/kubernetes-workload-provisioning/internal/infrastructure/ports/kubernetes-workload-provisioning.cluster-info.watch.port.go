/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER WATCH PORT (V.3 role 08)

 1. Role:
    - Streams changes of pods or events in the given namespaces until the context ends.
 2. Invariants:
    - An empty namespace name means all namespaces; no names means nothing is watched. Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type ClusterWatchPort interface {
	Watch(ctx context.Context, resource string, namespaces []string, emit func(contracts.WatchEvent) error) error
}

type ClusterNodeNetworkPort interface {
	NodeNetworks(ctx context.Context) (contracts.ClusterNetwork, error)
}
