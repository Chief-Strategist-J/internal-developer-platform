/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT SECRETS & APP CATALOG LOOKUP BRIDGES (X-03, I-83)

 1. Role:
    - Wires environmentmanagement.AppEnvSecretsBridge & servicecatalog.SecretRefVerifierBridge to secretsmanagement.Secrets,
    and provides ApplicationExists / GetAppName across environment-management, service-catalog, observability, and incidents.
 2. Invariants:
    - Every secret read/write zeroes temporary buffers immediately; fail-closed on nil provider or deadline exhaustion.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package bridges

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

const (
	envSecretsBridgeID = "environment-management-secrets-bridge"
	envSecretActor     = "environment-management"
	envSubjectKind     = "k8s_service_account"
	envSubjectRef      = "idp-system/environment-management"
	envSecretPrefix    = "environment-management/"
)

type EnvAppSecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewEnvAppSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *EnvAppSecretsBridge {
	return &EnvAppSecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func envSecPath(name string) string {
	clean := strings.Trim(strings.TrimSpace(strings.TrimPrefix(name, envSecretPrefix)), "/.")
	return envSecretPrefix + clean
}

func envSecRef(tenantID, path string) secretsmanagement.SecretRef {
	return secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: envSecretActor}
}

func (b *EnvAppSecretsBridge) spec(span, op, tenantID string) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: span, integrationID: envSecretsBridgeID, operation: op, hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
}

func (b *EnvAppSecretsBridge) StoreSecretVar(ctx context.Context, tenantID, secretName, plaintext string) (string, error) {
	return runBridgeCall(ctx, b.spec("bridge.env_secrets.store", "store_var", tenantID), "", func(callCtx context.Context) (string, error) {
		path := envSecPath(secretName)
		val := secretsmanagement.NewSecretValue([]byte(plaintext))
		defer val.Zeroize()
		cmd := secretsmanagement.WriteCommand{SecretRef: envSecRef(tenantID, path), Value: val}
		_, err := b.secrets.CreateSecret(callCtx, cmd)
		if isSecretConflict(err) {
			_, err = b.secrets.PutVersion(callCtx, cmd)
		}
		if err != nil {
			return "", err
		}
		sub := secretsmanagement.Subject{Kind: envSubjectKind, Ref: envSubjectRef}
		if gErr := b.secrets.BindSubject(callCtx, secretsmanagement.AccessCommand{SecretRef: envSecRef(tenantID, path), Subject: sub}); gErr != nil && !isSecretConflict(gErr) {
			return "", gErr
		}
		return path, nil
	})
}

func (b *EnvAppSecretsBridge) RotateSecretVar(ctx context.Context, tenantID, secretRef, newPlaintext string) (string, error) {
	return runBridgeCall(ctx, b.spec("bridge.env_secrets.rotate", "rotate_var", tenantID), "", func(callCtx context.Context) (string, error) {
		path := envSecPath(secretRef)
		val := secretsmanagement.NewSecretValue([]byte(newPlaintext))
		defer val.Zeroize()
		_, err := b.secrets.PutVersion(callCtx, secretsmanagement.WriteCommand{SecretRef: envSecRef(tenantID, path), Value: val})
		return path, err
	})
}

func (b *EnvAppSecretsBridge) RevokeSecretVar(ctx context.Context, tenantID, secretRef string) error {
	_, err := runBridgeCall(ctx, b.spec("bridge.env_secrets.revoke", "revoke_var", tenantID), struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, b.secrets.RevokeSecret(callCtx, envSecRef(tenantID, envSecPath(secretRef)))
	})
	return err
}

type OrchestratorAppLookupBridge struct {
	provider   func() deploymentorchestrator.AppCatalogBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorAppLookupBridge(provider func() deploymentorchestrator.AppCatalogBridgeProvider, hopTimeout time.Duration) *OrchestratorAppLookupBridge {
	return &OrchestratorAppLookupBridge{provider: provider, hopTimeout: hopTimeout}
}

func (b *OrchestratorAppLookupBridge) ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error) {
	_, ok, err := b.GetAppName(ctx, tenantID, appID)
	return ok, err
}

func (b *OrchestratorAppLookupBridge) GetAppName(ctx context.Context, tenantID, appID string) (string, bool, error) {
	p := b.provider()
	spec := bridgeCallSpec{
		spanName: "bridge.app_lookup.get", integrationID: "platform-app-catalog-lookup", operation: "get_app_summary",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: p == nil, providerName: "deployment orchestrator",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	res, err := runBridgeCall(ctx, spec, deploymentorchestrator.AppCatalogSummary{}, func(callCtx context.Context) (deploymentorchestrator.AppCatalogSummary, error) {
		sum, ok, gErr := p.GetApplicationSummary(callCtx, tenantID, appID)
		if !ok && gErr == nil {
			return deploymentorchestrator.AppCatalogSummary{}, nil
		}
		return sum, gErr
	})
	if err != nil || res.ID == "" {
		return "", false, err
	}
	return res.Name, true, nil
}

type ServiceCatalogSecretVerifierBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewServiceCatalogSecretVerifierBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ServiceCatalogSecretVerifierBridge {
	return &ServiceCatalogSecretVerifierBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *ServiceCatalogSecretVerifierBridge) SecretExists(ctx context.Context, tenantID, secretRef string) (bool, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.catalog_secret.exists", integrationID: "service-catalog-secrets-verifier", operation: "secret_exists",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, false, func(callCtx context.Context) (bool, error) {
		items, err := b.secrets.ListSecrets(callCtx, secretsmanagement.ListQuery{TenantID: tenantID, Limit: 200})
		if err != nil {
			return false, err
		}
		for _, it := range items {
			if it.Path == secretRef || it.PublicID == secretRef || it.ID == secretRef {
				return true, nil
			}
		}
		return false, nil
	})
}
