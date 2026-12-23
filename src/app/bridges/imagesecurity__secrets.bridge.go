/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY SECRETS & USAGE BRIDGES (X-03, I-83, I-15)

 1. Role:
    - Bridges ImageSecurity RegistrySecretsBridge to secretsmanagement.Secrets, ImageSecurity RegistryUsageBridge
    to deploymentorchestrator.RegistryUsageProvider, and Orchestrator RegistryLookupBridge to imagesecurity.
 2. Invariants:
    - Secrets live exclusively under image-security/registries/ and retrieved SecretValues are zeroized immediately.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package bridges

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	imagesecurity "internal-developer-platform/src/features/image-security"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

const (
	imgSecSecretsBridgeID = "image-security-secrets-bridge"
	imgSecActor           = "image-security"
	imgSecSubjectKind     = "k8s_service_account"
	imgSecSubjectRef      = "idp-system/image-security"
	imgSecPrefix          = "image-security/registries/"
)

type ImageSecuritySecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewImageSecuritySecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ImageSecuritySecretsBridge {
	return &ImageSecuritySecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *ImageSecuritySecretsBridge) spec(span, op, tenantID string) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: span, integrationID: imgSecSecretsBridgeID, operation: op, hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
}

func imgSecPath(idOrRef string) string {
	clean := strings.Trim(strings.TrimSpace(strings.TrimPrefix(idOrRef, imgSecPrefix)), "/.")
	return imgSecPrefix + clean
}

func imgSecRef(tenantID, path string) secretsmanagement.SecretRef {
	return secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: imgSecActor}
}

func imgSecGrant(ctx context.Context, s secretsmanagement.Secrets, tenantID, path string) error {
	sub := secretsmanagement.Subject{Kind: imgSecSubjectKind, Ref: imgSecSubjectRef}
	err := s.BindSubject(ctx, secretsmanagement.AccessCommand{SecretRef: imgSecRef(tenantID, path), Subject: sub})
	if isSecretConflict(err) {
		return nil
	}
	return err
}

func (b *ImageSecuritySecretsBridge) StoreRegistrySecret(ctx context.Context, tenantID, registryID string, creds imagesecurity.RegistrySecretPayload) (string, error) {
	return runBridgeCall(ctx, b.spec("bridge.imgsec_secrets.store", "store_registry_secret", tenantID), "", func(callCtx context.Context) (string, error) {
		path := imgSecPath(registryID)
		raw, _ := json.Marshal(creds)
		val := secretsmanagement.NewSecretValue(raw)
		defer val.Zeroize()
		cmd := secretsmanagement.WriteCommand{SecretRef: imgSecRef(tenantID, path), Value: val}
		_, err := b.secrets.CreateSecret(callCtx, cmd)
		if isSecretConflict(err) {
			_, err = b.secrets.PutVersion(callCtx, cmd)
		}
		if err != nil {
			return "", err
		}
		return path, imgSecGrant(callCtx, b.secrets, tenantID, path)
	})
}

func (b *ImageSecuritySecretsBridge) ReadRegistrySecret(ctx context.Context, tenantID, credentialRef string) (imagesecurity.RegistrySecretPayload, error) {
	var zero imagesecurity.RegistrySecretPayload
	return runBridgeCall(ctx, b.spec("bridge.imgsec_secrets.read", "read_registry_secret", tenantID), zero, func(callCtx context.Context) (imagesecurity.RegistrySecretPayload, error) {
		path := imgSecPath(credentialRef)
		if err := imgSecGrant(callCtx, b.secrets, tenantID, path); err != nil {
			return zero, err
		}
		sub := secretsmanagement.Subject{Kind: imgSecSubjectKind, Ref: imgSecSubjectRef}
		val, err := b.secrets.ReadSecret(callCtx, secretsmanagement.AccessCommand{SecretRef: imgSecRef(tenantID, path), Subject: sub})
		if err != nil {
			return zero, err
		}
		defer val.Zeroize()
		var out imagesecurity.RegistrySecretPayload
		_ = json.Unmarshal(val.Reveal(), &out)
		return out, nil
	})
}

func (b *ImageSecuritySecretsBridge) DeleteRegistrySecret(ctx context.Context, tenantID, credentialRef string) error {
	_, err := runBridgeCall(ctx, b.spec("bridge.imgsec_secrets.delete", "delete_registry_secret", tenantID), struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, b.secrets.RevokeSecret(callCtx, imgSecRef(tenantID, imgSecPath(credentialRef)))
	})
	return err
}

type ImageSecurityUsageBridge struct {
	provider   func() deploymentorchestrator.RegistryUsageProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewImageSecurityUsageBridge(provider func() deploymentorchestrator.RegistryUsageProvider, hopTimeout time.Duration) *ImageSecurityUsageBridge {
	return &ImageSecurityUsageBridge{provider: provider, hopTimeout: hopTimeout}
}

func (b *ImageSecurityUsageBridge) IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error) {
	p := b.provider()
	spec := bridgeCallSpec{
		spanName: "bridge.imgsec_usage.check", integrationID: "image-security-orchestrator-usage", operation: "is_registry_referenced",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: p == nil, providerName: "deployment orchestrator",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, false, func(callCtx context.Context) (bool, error) {
		return p.IsRegistryReferenced(callCtx, tenantID, registryID)
	})
}

type OrchestratorRegistryLookupBridge struct {
	provider   imagesecurity.RegistryLookupProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorRegistryLookupBridge(provider imagesecurity.RegistryLookupProvider, hopTimeout time.Duration) *OrchestratorRegistryLookupBridge {
	return &OrchestratorRegistryLookupBridge{provider: provider, hopTimeout: hopTimeout}
}

func (b *OrchestratorRegistryLookupBridge) RegistryExists(ctx context.Context, tenantID, registryID string) (bool, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_registry.exists", integrationID: "orchestrator-image-security-registry", operation: "registry_exists",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: b.provider == nil, providerName: "image security",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, false, func(callCtx context.Context) (bool, error) {
		_, err := b.provider.GetRegistrySummary(callCtx, tenantID, registryID)
		return err == nil, nil
	})
}

var (
	_ imagesecurity.RegistrySecretsBridge         = (*ImageSecuritySecretsBridge)(nil)
	_ imagesecurity.RegistryUsageBridge           = (*ImageSecurityUsageBridge)(nil)
	_ deploymentorchestrator.RegistryLookupBridge = (*OrchestratorRegistryLookupBridge)(nil)
)
