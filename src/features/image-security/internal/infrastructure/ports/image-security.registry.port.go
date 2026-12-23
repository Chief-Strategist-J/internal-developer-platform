/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY PORTS (V.3 role 08)

 1. Role:
    - Defines hexagonal outbound ports for container registry CRUD, OCI v2 connectivity probes,
    secrets storage, and deployment usage checks.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/image-security/internal/contracts"
)

type OutboxEvent struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       map[string]any
}

type RegistryRepositoryPort interface {
	CreateRegistry(ctx context.Context, reg contracts.Registry, evt OutboxEvent) (contracts.Registry, error)
	GetRegistryByID(ctx context.Context, tenantID, registryID string) (contracts.Registry, error)
	ListRegistries(ctx context.Context, filter contracts.RegistryListFilter) ([]contracts.Registry, error)
	CountRegistries(ctx context.Context, tenantID string) (int, error)
	UpdateRegistry(ctx context.Context, reg contracts.Registry, expectedVersion int64, evt OutboxEvent) (contracts.Registry, error)
	DeleteRegistry(ctx context.Context, tenantID, registryID string, expectedVersion int64, evt OutboxEvent) error
	UpdateRegistryTestResult(ctx context.Context, tenantID, registryID string, status contracts.RegistryStatus, res contracts.RegistryTestResult) error
	GetImageByID(ctx context.Context, tenantID, imageID string) (contracts.RegistryImage, error)
	ListImages(ctx context.Context, filter contracts.ImageListFilter) ([]contracts.RegistryImage, error)
}

type RegistrySecretPayload struct {
	Username string
	Secret   string
}

type RegistrySecretsPort interface {
	StoreRegistrySecret(ctx context.Context, tenantID, registryID string, creds RegistrySecretPayload) (string, error)
	ReadRegistrySecret(ctx context.Context, tenantID, credentialRef string) (RegistrySecretPayload, error)
	DeleteRegistrySecret(ctx context.Context, tenantID, credentialRef string) error
}

type OCIRegistryPort interface {
	ProbeRegistry(ctx context.Context, reg contracts.Registry, secret *RegistrySecretPayload) (contracts.RegistryTestResult, error)
}

type RegistryUsagePort interface {
	IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error)
}
