/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY <-> SERVICE CATALOG OWNERSHIP BRIDGE (X-03)

 1. Role:
    - Gives identity-integration the services a member owns and moves them through service-catalog.
 2. Invariants:
    - Errors pass through, so offboarding fails closed; zero inline comments below this header.
*/
package bridges

import (
	"context"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
)

type IdentityServiceOwnership struct {
	catalog servicecatalog.CatalogBridgeProvider
}

func NewIdentityServiceOwnership(catalog servicecatalog.CatalogBridgeProvider) IdentityServiceOwnership {
	return IdentityServiceOwnership{catalog: catalog}
}

func (b IdentityServiceOwnership) Category() string { return "services" }

func (b IdentityServiceOwnership) Owned(ctx context.Context, tenantID string, owners []string) ([]identityintegration.OwnedAsset, error) {
	found, err := b.catalog.ListOwnedServices(ctx, tenantID, owners)
	out := make([]identityintegration.OwnedAsset, 0, len(found))
	for _, s := range found {
		out = append(out, identityintegration.OwnedAsset{ID: s.ID, Name: s.Name})
	}
	return out, err
}

func (b IdentityServiceOwnership) Transfer(ctx context.Context, tenantID string, in identityintegration.OwnerTransfer) error {
	return b.catalog.ReassignServiceOwner(ctx, tenantID, in.AssetID, in.From, in.To)
}
