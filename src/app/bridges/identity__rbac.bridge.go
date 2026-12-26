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
)

const (
	identityRBACIntegrationID  = "identity-rbac-revocation-bridge"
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
	return b.call(ctx, tenantID, subjectID, func(callCtx context.Context) error {
		return b.provider.ForceRevokeIdentitySession(callCtx, tenantID, subjectID, sessionID, reason)
	})
}

func (b *IdentityRBACRevocationBridge) RevokeSignedOutSessions(ctx context.Context, tenantID, subjectID string, sessionIDs []string, reason string) error {
	return b.call(ctx, tenantID, subjectID, func(callCtx context.Context) error {
		return b.provider.RevokeSignedOutSessions(callCtx, tenantID, subjectID, sessionIDs, reason)
	})
}

func (b *IdentityRBACRevocationBridge) call(ctx context.Context, tenantID, subjectID string, revoke func(context.Context) error) error {
	spec := bridgeCallSpec{
		spanName: "bridge.identity_rbac.revoke", integrationID: identityRBACIntegrationID,
		operation: "revoke_session_and_pam", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "identity-rbac revocation",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("subject.id", subjectID)},
	}
	_, err := runBridgeCall(ctx, spec, struct{}{}, func(callCtx context.Context) (struct{}, error) {
		return struct{}{}, revoke(callCtx)
	})
	return err
}
