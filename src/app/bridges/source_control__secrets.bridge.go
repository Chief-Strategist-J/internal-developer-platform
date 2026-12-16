/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL <-> SECRETS MANAGEMENT BRIDGE (X-03, I-83, Q-08)

 1. Role:
    - Implements sourcecontrolintegration.SecretStore over secretsmanagement.Secrets via root index imports only.
 2. Invariants:
    - Fail-closed when Secrets capability is nil, disabled by kill switch, or deadline-exhausted.
    - Only secrets under source-control/ are granted to the service account before a read; the grant is audited.
    - Zeroizes retrieved SecretValue bytes immediately after copying into redacted Credential. Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/shared/kernel"
)

const (
	sciSecretsBridgeID   = "source-control-integration-secrets-bridge"
	sciSecretActor       = "source-control-integration"
	sciSecretSubjectKind = "k8s_service_account"
	sciSecretSubjectRef  = "idp-system/source-control-integration"
	sciSecretPathPrefix  = "source-control/"
	sciPublicIDPrefix    = "sec_"
	sciSecretsPageSize   = 100
)

type SourceControlSecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewSourceControlSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *SourceControlSecretsBridge {
	return &SourceControlSecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *SourceControlSecretsBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func sciServiceSubject() secretsmanagement.Subject {
	return secretsmanagement.Subject{Kind: sciSecretSubjectKind, Ref: sciSecretSubjectRef}
}

func sanitizeSecretPath(name string) string {
	trimmed := strings.ToLower(strings.Trim(strings.TrimSpace(name), "/._-"))
	if trimmed == "" {
		return sciSecretPathPrefix + "default"
	}
	if strings.HasPrefix(trimmed, sciSecretPathPrefix) {
		return trimmed
	}
	var out strings.Builder
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' || r == '/' {
			out.WriteRune(r)
		} else {
			out.WriteByte('-')
		}
	}
	return sciSecretPathPrefix + strings.Trim(out.String(), "/._-")
}

func (b *SourceControlSecretsBridge) resolvePath(ctx context.Context, tenantID, ref string) (string, error) {
	trimmed := strings.TrimSpace(ref)
	if !strings.HasPrefix(trimmed, sciPublicIDPrefix) {
		return sanitizeSecretPath(trimmed), nil
	}
	afterPath := ""
	for {
		list, err := b.secrets.ListSecrets(ctx, secretsmanagement.ListQuery{TenantID: tenantID, AfterPath: afterPath, Limit: sciSecretsPageSize})
		if err != nil {
			return "", err
		}
		for _, item := range list {
			if item.PublicID == trimmed {
				return item.Path, nil
			}
		}
		if len(list) < sciSecretsPageSize {
			break
		}
		next := list[len(list)-1].Path
		if next == "" || next == afterPath {
			break
		}
		afterPath = next
	}
	return "", kernel.NewPortError(kernel.PortErrorNotFound, "secret public id not found", nil)
}

func (b *SourceControlSecretsBridge) Resolve(ctx context.Context, tenantID, ref string) (sourcecontrolintegration.Credential, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.source_control_secrets.resolve", integrationID: sciSecretsBridgeID,
		operation: "resolve_secret", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, sourcecontrolintegration.Credential{}, func(callCtx context.Context) (sourcecontrolintegration.Credential, error) {
		path, err := b.resolvePath(callCtx, tenantID, ref)
		if err != nil {
			return sourcecontrolintegration.Credential{}, err
		}
		return b.readGranted(callCtx, tenantID, path)
	})
}

func (b *SourceControlSecretsBridge) readGranted(ctx context.Context, tenantID, path string) (sourcecontrolintegration.Credential, error) {
	if strings.HasPrefix(path, sciSecretPathPrefix) {
		if err := b.grant(ctx, tenantID, path); err != nil {
			return sourcecontrolintegration.Credential{}, err
		}
	}
	val, err := b.secrets.ReadSecret(ctx, secretsmanagement.AccessCommand{
		SecretRef: secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: sciSecretActor},
		Subject:   sciServiceSubject(),
	})
	if err != nil {
		return sourcecontrolintegration.Credential{}, err
	}
	defer val.Zeroize()
	return sourcecontrolintegration.NewCredential(string(val.Reveal())), nil
}

func (b *SourceControlSecretsBridge) grant(ctx context.Context, tenantID, path string) error {
	err := b.secrets.BindSubject(ctx, secretsmanagement.AccessCommand{
		SecretRef: secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: sciSecretActor},
		Subject:   sciServiceSubject(),
	})
	if isSecretConflict(err) {
		return nil
	}
	return err
}

func isSecretConflict(err error) bool {
	var port *kernel.PortError
	return errors.As(err, &port) && port.Kind == kernel.PortErrorConflict
}

func (b *SourceControlSecretsBridge) writeOrRotate(ctx context.Context, tenantID, path string, value sourcecontrolintegration.Credential) error {
	secretVal := secretsmanagement.NewSecretValue([]byte(value.Reveal()))
	defer secretVal.Zeroize()
	cmd := secretsmanagement.WriteCommand{
		SecretRef: secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: sciSecretActor},
		Value:     secretVal,
	}
	_, err := b.secrets.CreateSecret(ctx, cmd)
	if isSecretConflict(err) {
		_, err = b.secrets.PutVersion(ctx, cmd)
	}
	if err != nil {
		return err
	}
	return b.grant(ctx, tenantID, path)
}

func (b *SourceControlSecretsBridge) Store(ctx context.Context, tenantID, name string, value sourcecontrolintegration.Credential) (string, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.source_control_secrets.store", integrationID: sciSecretsBridgeID,
		operation: "store_secret", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		path := sanitizeSecretPath(name)
		if err := b.writeOrRotate(callCtx, tenantID, path, value); err != nil {
			return "", err
		}
		return path, nil
	})
}

var _ sourcecontrolintegration.SecretStore = (*SourceControlSecretsBridge)(nil)
