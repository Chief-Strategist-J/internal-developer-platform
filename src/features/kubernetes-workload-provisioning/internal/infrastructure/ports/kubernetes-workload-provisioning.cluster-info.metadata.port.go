/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER METADATA PERSISTENCE PORT (V.3 role 08)

 1. Role:
    - Durable storage keyed by the cluster owner (owning project, or the global scope for platform clusters) of operator-editable cluster metadata and the unregister flag.
 2. Invariants:
    - Save is optimistic: it writes rec.Version only when the stored version equals expectedVersion (or no row exists) and, when evt is set, stores the event in the same transaction; a stale version yields a precondition-failed error.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type ClusterMetadataPort interface {
	Get(ctx context.Context, ownerID, clusterID string) (*contracts.ClusterMetadataRecord, error)
	Save(ctx context.Context, rec contracts.ClusterMetadataRecord, expectedVersion int64, evt *contracts.ClusterEvent) (contracts.ClusterMetadataRecord, error)
}

type ClusterEventPort interface {
	Emit(ctx context.Context, evt contracts.ClusterEvent) error
}
