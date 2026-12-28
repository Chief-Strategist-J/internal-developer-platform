/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC CONNECTORS <-> SECRETS MANAGEMENT BRIDGE (X-03, I-83, STR-002.04)

 1. Role:
    - Reads the bearer token a cloud connection references, for the calling tenant only.
 2. Invariants:
    - Fail-closed when the Secrets capability is nil; the SecretValue is zeroized after copying.
*/
package bridges

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/shared/kernel"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

const (
	iacConnectorSecretsBridgeID = "infrastructure-as-code-connector-secrets-bridge"
	iacConnectorSecretActor     = "infrastructure-as-code"
	iacConnectorSubjectKind     = "k8s_service_account"
	iacConnectorSubjectRef      = "idp-system/infrastructure-as-code"
)

type IaCSecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewIaCSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *IaCSecretsBridge {
	return &IaCSecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *IaCSecretsBridge) RevokeToken(ctx context.Context, tenantID, path string) error {
	spec := bridgeCallSpec{
		spanName: "bridge.iac_connector_secrets.revoke", integrationID: iacConnectorSecretsBridgeID, operation: "revoke_token", hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	_, err := runBridgeCall(ctx, spec, false, func(callCtx context.Context) (bool, error) {
		err := b.secrets.RevokeSecret(callCtx, secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: iacConnectorSecretActor})
		var port *kernel.PortError
		if errors.As(err, &port) && (port.Kind == kernel.PortErrorConflict || port.Kind == kernel.PortErrorNotFound) {
			return true, nil
		}
		return err == nil, err
	})
	return err
}

func (b *IaCSecretsBridge) ReadToken(ctx context.Context, tenantID, path string) (string, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.iac_connector_secrets.read", integrationID: iacConnectorSecretsBridgeID, operation: "read_token", hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		ref := secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: iacConnectorSecretActor}
		subject := secretsmanagement.Subject{Kind: iacConnectorSubjectKind, Ref: iacConnectorSubjectRef}
		err := b.secrets.BindSubject(callCtx, secretsmanagement.AccessCommand{SecretRef: ref, Subject: subject})
		if err != nil && !isSecretConflict(err) {
			return "", err
		}
		val, err := b.secrets.ReadSecret(callCtx, secretsmanagement.AccessCommand{SecretRef: ref, Subject: subject})
		if err != nil {
			return "", err
		}
		defer val.Zeroize()
		return string(val.Reveal()), nil
	})
}
