package ports

import (
	"context"
	"errors"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
)

type DNSZone struct {
	Region            string
	RequestsPerSecond int
	TenantID          string
	Provider          string
	ZoneRef           string
	CloudConnectionID string
}

type DomainKey struct {
	TenantID string
	DomainID string
}

type PageQuery struct {
	Limit  int
	LastID string
}

type CloudCredential struct {
	Provider  string
	ProjectID string
	Token     string
	AccessKey string
	SecretKey string
}

type CloudCredentialPort interface {
	FederatedCredential(ctx context.Context, tenantID string, connectionID string) (CloudCredential, error)
}

type DNSProviderPort interface {
	UpsertRecord(ctx context.Context, zone DNSZone, record contracts.DNSRecord) error
	DeleteRecord(ctx context.Context, zone DNSZone, record contracts.DNSRecord) error
	ListRecords(ctx context.Context, zone DNSZone, name string) ([]contracts.DNSRecord, error)
}

type NetworkDomainRepositoryPort interface {
	CreateNetworkDomain(ctx context.Context, tenantID string, domain contracts.NetworkDomain) error
	GetNetworkDomain(ctx context.Context, key DomainKey) (contracts.NetworkDomain, error)
	ListNetworkDomains(ctx context.Context, tenantID string, page PageQuery) ([]contracts.NetworkDomain, error)
	UpdateNetworkDomain(ctx context.Context, tenantID string, domain contracts.NetworkDomain, event DomainOutboxEvent) (contracts.NetworkDomain, error)
	DeleteNetworkDomain(ctx context.Context, key DomainKey, version int64, event DomainOutboxEvent) error
	CountPublishedRecords(ctx context.Context, key DomainKey) (int, error)
	GetCertificateStatus(ctx context.Context, key DomainKey) (contracts.CertificateStatusView, error)
}

var ErrDNSOutcomeUnknown = errors.New("the DNS provider outcome is unknown")

type UnsettledRecord struct {
	Key      DomainKey
	RecordID string
}

type DNSRecordRepositoryPort interface {
	GetDNSSettings(ctx context.Context, tenantID string) (contracts.DNSSettings, error)
	SaveDNSSettings(ctx context.Context, tenantID string, in contracts.DNSSettings) (contracts.DNSSettings, error)
	ListUnsettledRecords(ctx context.Context) ([]UnsettledRecord, error)
	CreateRecord(ctx context.Context, tenantID string, record contracts.DNSRecord) error
	GetRecord(ctx context.Context, key DomainKey, recordID string) (contracts.DNSRecord, error)
	ListDomainRecords(ctx context.Context, key DomainKey, page PageQuery) ([]contracts.DNSRecord, error)
	UpdateRecord(ctx context.Context, tenantID string, record contracts.DNSRecord) (contracts.DNSRecord, error)
	DeleteRecord(ctx context.Context, key DomainKey, record contracts.DNSRecord) error
}

type GatewayAttachmentPort interface {
	AttachDomain(ctx context.Context, tenantID, hostname, gatewayID string) (string, error)
	DetachDomain(ctx context.Context, tenantID, hostname, gatewayID string) (string, error)
}
