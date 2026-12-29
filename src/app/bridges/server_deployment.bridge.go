/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT BRIDGES (V.3 role 14, X-05)

 1. Role:
    - Private key custody over secrets-management and commit archive download over source-control-integration.
 2. Invariants:
    - Fail-closed when a provider is unavailable; key bytes are zeroized by the caller and never logged.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
)

const (
	serverDeploymentSecretsBridgeID = "server-deployment-secrets-bridge"
	serverDeploymentActor           = "server-deployment"
	serverDeploymentSubjectKind     = "k8s_service_account"
	serverDeploymentSubjectRef      = "idp-system/server-deployment"
)

type ServerDeploymentKeys struct {
	Secrets    secretsmanagement.Secrets
	HopTimeout time.Duration
	disabled   atomic.Bool
}

func (b *ServerDeploymentKeys) call(ctx context.Context, operation, tenantID string, fn func(context.Context) ([]byte, error)) ([]byte, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.server_deployment_secrets." + operation, integrationID: serverDeploymentSecretsBridgeID, operation: operation,
		hopTimeout: b.HopTimeout, disabled: &b.disabled, providerNil: b.Secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, nil, fn)
}

func serverDeploymentRef(tenantID, path string) secretsmanagement.SecretRef {
	return secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: serverDeploymentActor}
}

func (b *ServerDeploymentKeys) Store(ctx context.Context, tenantID, path string, key []byte) error {
	_, err := b.call(ctx, "store_key", tenantID, func(ctx context.Context) ([]byte, error) {
		value := secretsmanagement.NewSecretValue(key)
		defer value.Zeroize()
		_, err := b.Secrets.CreateSecret(ctx, secretsmanagement.WriteCommand{SecretRef: serverDeploymentRef(tenantID, path), Value: value})
		return nil, err
	})
	return err
}

func (b *ServerDeploymentKeys) Read(ctx context.Context, tenantID, path string) ([]byte, error) {
	return b.call(ctx, "read_key", tenantID, func(ctx context.Context) ([]byte, error) {
		cmd := secretsmanagement.AccessCommand{
			SecretRef: serverDeploymentRef(tenantID, path),
			Subject:   secretsmanagement.Subject{Kind: serverDeploymentSubjectKind, Ref: serverDeploymentSubjectRef},
		}
		if err := b.Secrets.BindSubject(ctx, cmd); err != nil && !isSecretConflict(err) {
			return nil, err
		}
		value, err := b.Secrets.ReadSecret(ctx, cmd)
		if err != nil {
			return nil, err
		}
		defer value.Zeroize()
		return append([]byte(nil), value.Reveal()...), nil
	})
}

func (b *ServerDeploymentKeys) Delete(ctx context.Context, tenantID, path string) error {
	_, err := b.call(ctx, "revoke_key", tenantID, func(ctx context.Context) ([]byte, error) {
		return nil, b.Secrets.RevokeSecret(ctx, serverDeploymentRef(tenantID, path))
	})
	return err
}

type ServerDeploymentSource struct{ Source SourceBuildProvider }

func (b *ServerDeploymentSource) Archive(ctx context.Context, tenantID, repositoryID, commitSHA string, maxBytes int) ([]byte, error) {
	source := b.Source()
	if source == nil {
		return nil, errSourceUnavailable
	}
	return source.DownloadSourceArchive(ctx, sourcecontrolintegration.BuildArchiveQuery{TenantID: tenantID, RepositoryID: repositoryID, CommitSHA: commitSHA, MaxBytes: maxBytes})
}
