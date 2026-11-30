/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports ServiceCatalogModule, BuildModule, and CatalogBridgeProvider for X-03 cross-feature bridges.
    - Internal services, adapters, and ports remain unexposed outside this package.
*/
package servicecatalog

import "context"

type CatalogServiceSummary struct {
	ID     string
	Name   string
	Owner  string
	Status string
}

type CatalogBridgeProvider interface {
	GetServiceOwner(ctx context.Context, tenantID string, serviceID string) (CatalogServiceSummary, error)
}
