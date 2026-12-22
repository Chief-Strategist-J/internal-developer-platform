/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL PORTS (V.3 role 08)

 1. Role:
    - Outbound repository, DNS TXT verification, ACME/TLS issuer, app existence, and secrets ref ports.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
)

type DomainOutboxEvent struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       map[string]any
}

type DeleteDomainInput struct {
	TenantID        string
	AppID           string
	DomainID        string
	ExpectedVersion int64
	Event           DomainOutboxEvent
}

type AppDomainRepositoryPort interface {
	CountDomainsByApp(ctx context.Context, tenantID, appID string) (int, error)
	CreateDomain(ctx context.Context, dom catalogContracts.AppDomain, evt DomainOutboxEvent) (catalogContracts.AppDomain, error)
	GetDomainByID(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.AppDomain, error)
	ListDomains(ctx context.Context, filter catalogContracts.DomainListFilter) ([]catalogContracts.AppDomain, error)
	UpdateDomain(ctx context.Context, dom catalogContracts.AppDomain, expectedVersion int64, evt DomainOutboxEvent) (catalogContracts.AppDomain, error)
	DeleteDomain(ctx context.Context, in DeleteDomainInput) error
	SaveCertificate(ctx context.Context, domID string, cert catalogContracts.Certificate, op catalogContracts.DomainAsyncOperation, evt DomainOutboxEvent) (catalogContracts.DomainAsyncOperation, error)
	GetCertificateByDomain(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.Certificate, error)
}

type DNSVerifierPort interface {
	VerifyTXTRecord(ctx context.Context, recordName, expectedValue string) (bool, error)
}

type TLSCertIssuerPort interface {
	RequestCertificate(ctx context.Context, dom catalogContracts.AppDomain, issuer, challenge string) (catalogContracts.Certificate, error)
}

type AppLookupPort interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type SecretRefVerifierPort interface {
	SecretExists(ctx context.Context, tenantID, secretRef string) (bool, error)
}
