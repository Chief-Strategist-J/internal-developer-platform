/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY <-> RBAC REVOCATION BRIDGE (X-03, I-04, I-06, ID-06)

 1. Role:
    - Bridges identity-integration suspension, logout, and SSF/CAEP signals to
      rbac.RBACRevocationProvider to kill active sessions, SSE/WebSocket streams, and JIT PAM grants.
 2. Invariants:
    - Fail-closed when provider is nil or kill-switched; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	rbac "internal-developer-platform/src/features/role-based-access-control"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	identityRBACIntegrationID = "identity-rbac-revocation-bridge"
	defaultIdentityRBACTimeout = 3 * time.Second
)

type IdentityRBACRevocationBridge struct {
	provider   rbac.RBACRevocationProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewIdentityRBACRevocationBridge(provider rbac.RBACRevocationProvider) *IdentityRBACRevocationBridge {
	return &IdentityRBACRevocationBridge{
		provider:   provider,
		hopTimeout: defaultIdentityRBACTimeout,
	}
}

func (b *IdentityRBACRevocationBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *IdentityRBACRevocationBridge) RevokeSessionAndPAMGrants(ctx context.Context, tenantID, subjectID, sessionID, reason string) error {
	start := time.Now()
	err := observability.WithClientSpan(ctx, "bridge.identity_rbac.revoke", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("identity-rbac revocation bridge disabled by runtime kill switch")
		}
		if b.provider == nil {
			return errors.NewDownstreamUnavailableError("identity-rbac revocation provider unavailable")
		}
		if err := resilience.ValidateDeadlineBudget(spanCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		callCtx := spanCtx
		if _, hasDeadline := spanCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			callCtx, cancel = context.WithTimeout(spanCtx, b.hopTimeout)
			defer cancel()
		}
		return b.provider.ForceRevokeIdentitySession(callCtx, tenantID, subjectID, sessionID, reason)
	},
		attribute.String("integration.id", identityRBACIntegrationID),
		attribute.String("tenant.id", tenantID),
		attribute.String("subject.id", subjectID),
	)
	if err != nil {
		observability.RecordIntegrationCall(identityRBACIntegrationID, "revoke_session_and_pam", "error", "unavailable", time.Since(start))
		return err
	}
	observability.RecordIntegrationCall(identityRBACIntegrationID, "revoke_session_and_pam", "success", "", time.Since(start))
	return nil
}

