/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY <-> MEMBER-OWNED RECORDS BRIDGE

 1. Role:
    - Gives identity-integration one offboarding category per feature whose records name an owner.
 2. Invariants:
    - Errors pass through, so offboarding fails closed.
*/
package bridges

import (
	"context"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	"internal-developer-platform/src/shared/types"
)

type IdentityRecordOwnership struct {
	category string
	source   types.OwnershipSource
}

func NewIdentityRecordOwnership(category string, source types.OwnershipSource) IdentityRecordOwnership {
	return IdentityRecordOwnership{category: category, source: source}
}

func (b IdentityRecordOwnership) Category() string { return b.category }

func (b IdentityRecordOwnership) Owned(ctx context.Context, tenantID string, owners []string) ([]identityintegration.OwnedAsset, error) {
	found, err := b.source.ListOwned(ctx, tenantID, owners)
	out := make([]identityintegration.OwnedAsset, 0, len(found))
	for _, r := range found {
		out = append(out, identityintegration.OwnedAsset{ID: r.ID, Name: r.Name})
	}
	return out, err
}

func (b IdentityRecordOwnership) Transfer(ctx context.Context, tenantID string, in identityintegration.OwnerTransfer) error {
	return b.source.ReassignOwner(ctx, tenantID, in.AssetID, in.From, in.To)
}
