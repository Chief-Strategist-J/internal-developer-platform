/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY <-> SECRETS MANAGEMENT BRIDGE (X-03, I-83, Q-08)

 1. Role:
    - Stores, reads and revokes monitoring connection tokens in secrets management, which encrypts them at rest.
 2. Invariants:
    - Fail closed when secrets management is missing or the deadline is spent.
    - Each service account is granted only paths under its own feature; values are zeroized after use.
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	obsSecretsBridgeID   = "centralized-observability-secrets-management"
	obsSecretActor       = "centralized-observability"
	obsSecretSubjectKind = "k8s_service_account"
	obsSecretSubjectRef  = "idp-system/centralized-observability"
	obsSecretPathPrefix  = "centralized-observability/"
	gitSecretsBridgeID   = "gitops-reconciliation-secrets-management"
	gitSecretActor       = "gitops-reconciliation"
	gitSecretSubjectRef  = "idp-system/gitops-reconciliation"
	gitSecretPathPrefix  = "gitops-reconciliation/"
)

type ObservabilitySecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration

	id, actor, subject, prefix string
}

func NewObservabilitySecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ObservabilitySecretsBridge {
	return &ObservabilitySecretsBridge{secrets: secrets, hopTimeout: hopTimeout,
		id: obsSecretsBridgeID, actor: obsSecretActor, subject: obsSecretSubjectRef, prefix: obsSecretPathPrefix}
}

func NewGitOpsSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ObservabilitySecretsBridge {
	return &ObservabilitySecretsBridge{secrets: secrets, hopTimeout: hopTimeout,
		id: gitSecretsBridgeID, actor: gitSecretActor, subject: gitSecretSubjectRef, prefix: gitSecretPathPrefix}
}

func NewIdentitySecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *ObservabilitySecretsBridge {
	return &ObservabilitySecretsBridge{secrets: secrets, hopTimeout: hopTimeout, id: "identity-integration-secrets-management",
		actor: "identity-integration", subject: "idp-system/identity-integration", prefix: "identity-integration/"}
}

func (b *ObservabilitySecretsBridge) call(ctx context.Context, tenantID, operation string, fn func(context.Context) (string, error)) (string, error) {
	return runBridgeCall(ctx, bridgeCallSpec{
		spanName: "bridge.observability_secrets." + operation, integrationID: b.id,
		operation: operation, hopTimeout: b.hopTimeout,
		providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}, "", fn)
}

func (b *ObservabilitySecretsBridge) access(tenantID, path string) secretsmanagement.AccessCommand {
	return secretsmanagement.AccessCommand{
		SecretRef: secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: b.actor},
		Subject:   secretsmanagement.Subject{Kind: obsSecretSubjectKind, Ref: b.subject},
	}
}

func (b *ObservabilitySecretsBridge) owned(path string) error {
	if !strings.HasPrefix(path, b.prefix) {
		return sharedErrors.NewForbiddenError("secret is not owned by " + b.actor)
	}
	return nil
}

func (b *ObservabilitySecretsBridge) Store(ctx context.Context, tenantID, name, token string) (string, error) {
	return b.call(ctx, tenantID, "store_secret", func(callCtx context.Context) (string, error) {
		path := b.prefix + name
		value := secretsmanagement.NewSecretValue([]byte(token))
		defer value.Zeroize()
		access := b.access(tenantID, path)
		if _, err := b.secrets.CreateSecret(callCtx, secretsmanagement.WriteCommand{SecretRef: access.SecretRef, Value: value}); err != nil {
			return "", err
		}
		return path, b.secrets.BindSubject(callCtx, access)
	})
}

func (b *ObservabilitySecretsBridge) Reveal(ctx context.Context, tenantID, ref string) (string, error) {
	return b.call(ctx, tenantID, "resolve_secret", func(callCtx context.Context) (string, error) {
		if err := b.owned(ref); err != nil {
			return "", err
		}
		value, err := b.secrets.ReadSecret(callCtx, b.access(tenantID, ref))
		if err != nil {
			return "", err
		}
		defer value.Zeroize()
		return string(value.Reveal()), nil
	})
}

func (b *ObservabilitySecretsBridge) Revoke(ctx context.Context, tenantID, ref string) error {
	_, err := b.call(ctx, tenantID, "revoke_secret", func(callCtx context.Context) (string, error) {
		if err := b.owned(ref); err != nil {
			return "", err
		}
		return "", b.secrets.RevokeSecret(callCtx, b.access(tenantID, ref).SecretRef)
	})
	return err
}
