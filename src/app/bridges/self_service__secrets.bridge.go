/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING <-> SECRETS MANAGEMENT BRIDGE (X-03, I-83, Q-08)

 1. Role:
    - Implements the self-service GCP credential store over secretsmanagement.Secrets via root index imports only.
 2. Invariants:
    - Fail-closed when the Secrets capability is nil or the deadline is exhausted.
    - Only secrets under self-service-provisioning/ are written or read; the service account is granted before each read and the grant is audited.
    - Zeroizes the retrieved SecretValue immediately after copying. Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

const (
	sspSecretsBridgeID   = "self-service-provisioning-secrets-bridge"
	sspSecretActor       = "self-service-provisioning"
	sspSecretSubjectKind = "k8s_service_account"
	sspSecretSubjectRef  = "idp-system/self-service-provisioning"
	sspSecretPathPrefix  = "self-service-provisioning/"
)

type SelfServiceSecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewSelfServiceSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *SelfServiceSecretsBridge {
	return &SelfServiceSecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *SelfServiceSecretsBridge) spec(span, operation, tenantID string) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: span, integrationID: sspSecretsBridgeID, operation: operation, hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
}

func sspSecretPath(name string) string {
	return sspSecretPathPrefix + strings.Trim(strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, sspSecretPathPrefix))), "/._-")
}

func sspRef(tenantID, path string) secretsmanagement.SecretRef {
	return secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: sspSecretActor}
}

func sspSubject() secretsmanagement.Subject {
	return secretsmanagement.Subject{Kind: sspSecretSubjectKind, Ref: sspSecretSubjectRef}
}

func (b *SelfServiceSecretsBridge) grant(ctx context.Context, tenantID, path string) error {
	err := b.secrets.BindSubject(ctx, secretsmanagement.AccessCommand{SecretRef: sspRef(tenantID, path), Subject: sspSubject()})
	if isSecretConflict(err) {
		return nil
	}
	return err
}

func (b *SelfServiceSecretsBridge) Store(ctx context.Context, tenantID, name, value string) (string, error) {
	return runBridgeCall(ctx, b.spec("bridge.self_service_secrets.store", "store_secret", tenantID), "", func(callCtx context.Context) (string, error) {
		path := sspSecretPath(name)
		secretVal := secretsmanagement.NewSecretValue([]byte(value))
		defer secretVal.Zeroize()
		cmd := secretsmanagement.WriteCommand{SecretRef: sspRef(tenantID, path), Value: secretVal}
		_, err := b.secrets.CreateSecret(callCtx, cmd)
		if isSecretConflict(err) {
			_, err = b.secrets.PutVersion(callCtx, cmd)
		}
		if err != nil {
			return "", err
		}
		return path, b.grant(callCtx, tenantID, path)
	})
}

func (b *SelfServiceSecretsBridge) Resolve(ctx context.Context, tenantID, ref string) (string, error) {
	return runBridgeCall(ctx, b.spec("bridge.self_service_secrets.resolve", "resolve_secret", tenantID), "", func(callCtx context.Context) (string, error) {
		path := sspSecretPath(ref)
		if err := b.grant(callCtx, tenantID, path); err != nil {
			return "", err
		}
		val, err := b.secrets.ReadSecret(callCtx, secretsmanagement.AccessCommand{SecretRef: sspRef(tenantID, path), Subject: sspSubject()})
		if err != nil {
			return "", err
		}
		defer val.Zeroize()
		return string(val.Reveal()), nil
	})
}
