/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG PORTS (V.3 role 08)

 1. Role:
    - Outbound repository, secrets-management, and app-lookup ports for per-app environment variables and config.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

type AppEnvOutboxEvent struct {
	ID          string
	AggregateID string
	EventType   string
	Payload     map[string]any
}

type ReplaceEnvVarsInput struct {
	TenantID    string
	AppID       string
	List        contracts.EnvVariableList
	ExpectedRev int64
	Event       AppEnvOutboxEvent
}

type DeleteEnvVarRepoInput struct {
	TenantID    string
	AppID       string
	Environment string
	Key         string
	ExpectedRev int64
	Event       AppEnvOutboxEvent
}

type SaveEnvConfigInput struct {
	TenantID    string
	AppID       string
	Config      contracts.EnvironmentConfig
	ExpectedRev int64
	Event       AppEnvOutboxEvent
}

type AppEnvRepositoryPort interface {
	GetEnvVariables(ctx context.Context, tenantID, appID, envName string) (contracts.EnvVariableList, error)
	ReplaceEnvVariables(ctx context.Context, in ReplaceEnvVarsInput) (contracts.EnvVariableList, error)
	DeleteEnvVariable(ctx context.Context, in DeleteEnvVarRepoInput) (contracts.EnvVariableList, error)
	GetEnvConfig(ctx context.Context, tenantID, appID, envName string) (contracts.EnvironmentConfig, error)
	SaveEnvConfig(ctx context.Context, in SaveEnvConfigInput) (contracts.EnvironmentConfig, error)
	AppendOutboxEvent(ctx context.Context, tenantID string, evt AppEnvOutboxEvent) error
}

type AppEnvSecretsPort interface {
	StoreSecretVar(ctx context.Context, tenantID, secretName, plaintext string) (string, error)
	RotateSecretVar(ctx context.Context, tenantID, secretRef, newPlaintext string) (string, error)
	RevokeSecretVar(ctx context.Context, tenantID, secretRef string) error
}

type EnvAppLookupPort interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}
