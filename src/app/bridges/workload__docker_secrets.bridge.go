/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD DOCKER <-> SECRETS MANAGEMENT BRIDGE (X-03, I-83, Q-08)

 1. Role:
    - Resolves the secrets-management entries referenced by Docker host credentials and container environment secretRefs for kubernetes-workload-provisioning.
 2. Invariants:
    - Fail-closed when the Secrets capability is nil or the deadline is exhausted; only the calling tenant's secrets are addressable.
    - The service account is granted before each read and the retrieved SecretValue is zeroized immediately after copying. Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

const (
	wkDockerSecretsBridgeID = "kubernetes-workload-provisioning-docker-secrets-bridge"
	wkDockerSecretActor     = "kubernetes-workload-provisioning"
	wkDockerSubjectKind     = "k8s_service_account"
	wkDockerSubjectRef      = "idp-system/kubernetes-workload-provisioning"
)

type WorkloadDockerSecretsBridge struct {
	secrets    secretsmanagement.Secrets
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadDockerSecretsBridge(secrets secretsmanagement.Secrets, hopTimeout time.Duration) *WorkloadDockerSecretsBridge {
	return &WorkloadDockerSecretsBridge{secrets: secrets, hopTimeout: hopTimeout}
}

func (b *WorkloadDockerSecretsBridge) ResolveDockerSecret(ctx context.Context, tenantID string, ref kubernetesworkloadprovisioning.DockerSecretRef) (string, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.workload_docker_secrets.resolve", integrationID: wkDockerSecretsBridgeID, operation: "resolve_secret", hopTimeout: b.hopTimeout,
		disabled: &b.disabled, providerNil: b.secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		secretRef := secretsmanagement.SecretRef{TenantID: tenantID, Path: ref.Path, Actor: wkDockerSecretActor}
		subject := secretsmanagement.Subject{Kind: wkDockerSubjectKind, Ref: wkDockerSubjectRef}
		err := b.secrets.BindSubject(callCtx, secretsmanagement.AccessCommand{SecretRef: secretRef, Subject: subject})
		if err != nil && !isSecretConflict(err) {
			return "", err
		}
		val, err := b.secrets.ReadSecret(callCtx, secretsmanagement.AccessCommand{SecretRef: secretRef, Subject: subject})
		if err != nil {
			return "", err
		}
		defer val.Zeroize()
		return string(val.Reveal()), nil
	})
}
