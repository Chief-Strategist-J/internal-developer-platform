/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OWNED RECORD CONTRACT

  - One shape for every feature whose records name an owner, so offboarding can list and hand them over.
*/
package types

import "context"

type OwnedRecord struct {
	ID   string
	Name string
}

type OwnershipSource interface {
	ListOwned(ctx context.Context, tenantID string, owners []string) ([]OwnedRecord, error)
	ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error
}
